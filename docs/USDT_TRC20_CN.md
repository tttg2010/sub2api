# Usmanta v2｜USDT（TRC20）充值：imToken 钱包直收

> 更新：2026-12-22（纽约时间）。代码和本地测试已完成，**未部署，未做实款验证**。

用户把 USDT 转到我们的 imToken TRON 钱包，后端通过 TronGrid 读取链上已确认的转账，匹配订单后按 **1 USDT = 1 USD** 增加余额。系统只保存收款地址，不需要也不得保存助记词或私钥。

表名 `gate_usdt_*`、接口路径 `/gate-usdt` 和代码中的 `GateUSDT` 是早期 Gate 方案留下的名称。生产库已有这些表，因此保留；现在与 Gate 无关，旧的 `GATE_USDT_*` 环境变量也不再读取。

## 付款流程

1. 用户输入整数美元金额，系统生成 15 分钟有效的订单，应付金额带唯一尾数，例如 `10.012345 USDT`。
2. 用户复制金额和地址转账。手机端有“打开 imToken 付款”按钮。imToken 没有公开可预填 TRC20 转账的链接，所以按钮只打开钱包资产页。
3. 后端每分钟扫描一次。金额、地址、时间和 TxID 都符合才入账，尾数不计入余额。
4. 少付、多付、超时或无法唯一匹配的转账不会自动入账，由管理员处理。

## 到账判断

- 只查询 `https://api.trongrid.io`，只认官方 USDT 合约 `TR7NHqjeKQxGTCi8q8ZY4pL8otSzgjLj6t`。
- 转账列表使用 `only_confirmed=true`。可能入账的交易会再从 `walletsolidity` 读取一次，核对执行结果、时间、合约、收款地址和金额。
- 任一分页失败，本轮不推进扫描时间，下轮重查。每轮至少回查 72 小时。
- 超过 3 分钟没有成功扫描，或链上区块过旧时，停止接新单并隐藏收款地址。
- 每个 TxID 只能使用一次。入账、余额、充值记录和审计在同一数据库事务内完成。

## 管理员核对入账

位置：订单管理 → USDT → **核对入账**。输入 TxID 后先核对，再确认。

- 金额与应付完全一致：按订单面额入账。其他金额：按链上实收 1:1 入账。
- 早于下单时间、已使用、或已对应其他用户订单的转账会被拒绝。
- 下单后已有人工加款时，需要额外勾选确认，防止重复加款。
- 只有登录的管理员可以操作，管理 API 密钥无此权限。审计动作为 `GATE_USDT_SETTLED`，记录管理员 ID。
- 金额不符的转账无法证明付款人是谁，入账前要先核实用户身份。**不要改用“增加余额”处理**，那样不会结单，也不占用 TxID。
- 只能核对扫描器已记录的转账。刚付款请等几分钟。

## 服务器配置

```ini
USDT_TRC20_ENABLED=false
USDT_TRC20_SCAN_ONLY=false
USDT_TRC20_MATCH_MODE=exact
USDT_TRC20_MIN_USD=10
USDT_TRC20_ADDRESS=<TRON 收款地址>
TRONGRID_API_KEY_FILE=/etc/sub2api/trongrid-api-key
```

| `ENABLED` | `SCAN_ONLY` | 接新单 | 扫描并入账 |
| --- | --- | --- | --- |
| `false` | `false` | 否 | 否 |
| 任意 | `true` | 否 | 是 |
| `true` | `false` | 是 | 是 |

- 不配置 Key 也能运行，但可能被限流。配置了 `_FILE` 而文件缺失或为空时，功能保持关闭。
- `MATCH_MODE=bounded` 允许多付不超过 `0.000100 USDT`，默认 `exact`。
- 还需在后台开启支付，并允许余额充值。`USDT_TRC20_MIN_USD` 是 USDT 单独的最低充值额，不影响其他支付方式；不设置时沿用后台最低额，填写无效值时功能保持关闭。最高额和日限额沿用后台设置。
- 修改后需重启服务。

## 上线顺序

部署必须按 `usmanta-v2-deploy` 流程执行。

1. 两个开关都为 `false` 发布。确认迁移 `257_usdt_manual_settlement.sql` 已执行，原有支付正常。
2. 设 `SCAN_ONLY=true`，确认 `gate_usdt_scan_state.last_success_at` 每分钟更新。
3. 设 `ENABLED=true`、`SCAN_ONLY=false`。建一笔测试单，逐字符核对页面地址、二维码和 imToken 钱包地址。
4. 小额实款付一次，核对订单、余额、充值记录和审计，再等一轮扫描确认没有重复入账。

停收：设 `SCAN_ONLY=true`，继续处理在途付款。更换地址前先处理完旧地址的订单，新配置不会扫描旧地址。

迁移 257 只新增 `gate_usdt_settlements` 表（人工入账记录），回退到旧程序时可以保留。

## 测试

```sh
# backend/，需要 initdb 和 pg_ctl
TMPDIR=/tmp GATE_USDT_TEST_POSTGRES=1 go test -count=1 -run GateUSDT \
  ./internal/service ./internal/repository ./internal/server/routes ./internal/handler ./internal/handler/admin
go test -count=1 ./internal/payment/tronwallet ./internal/pkg/adminaccess ./migrations
# frontend/
node_modules/.bin/vitest run src/components/payment src/components/admin/payment src/i18n
```
