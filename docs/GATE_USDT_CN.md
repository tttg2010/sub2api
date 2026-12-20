# Usmanta v2｜USDT 接入经验与发布交接

> 更新：2026-12-20（纽约时间）｜项目：Usmanta v2 / MantAPI｜渠道：Gate 账户直收 USDT，网络 TRON（TRC20）
>
> **当前停点：本地实现和模拟验证已完成，收款配置默认关闭。本次未部署、未连接真实 Gate 账户、未验证实款到账。** 下一步是核对发布基线和独立账户，安全配置只读凭据，再按授权分阶段验证。不要直接向截图中的地址转账测试。

## 1. 接手先看

| 项目 | 已确认 | 仍待确认 |
| --- | --- | --- |
| 源码 | 本地 `sub2api-auth-v030`，分支 `feat/mantapi-auth-legal-v0.2.30`，基线 `c1df42eca` | USDT 改动尚在工作区，含未跟踪的新文件。基线提交本身不包含本次接入，尚无 USDT 发布提交或制品摘要 |
| 部署 | 本地部署记录的 V1.5 是客服和售后微信二维码变更 | 不代表 USDT 已上线。发布前重新核对实际在运行的版本、程序摘要、前端和数据库迁移 |
| 地址 | 用户提供的 Gate 图片、文字、部署配置和重新生成的二维码一致；TRON 主网 Base58Check 通过 | 尚未用 Gate 私有 API 证明地址归属、权限可用或地址未被其他系统共用 |
| 开关 | 本地 `GATE_USDT_ENABLED=false`、`GATE_USDT_SCAN_ONLY=false`、`GATE_USDT_MATCH_MODE=exact` | 未核实线上环境；本地文件不会自动部署或加载 |
| 功能 | 独立建单、扫码、私有流水对账、余额入账、人工加款保护、用户和管理员只读订单列表 | 不含通用网关退款、USDT 人工结单按钮、合并财务报表或管理端凭据编辑器 |
| 验证 | 离线 Gate 模拟、临时 PostgreSQL、前端专项测试、浏览器视口检查通过 | 未做完整生产制品验收、线上迁移、实款闭环或支付合规审计 |

### 本地材料在哪里

以 `usmanta v2/` 工作区为起点。**业务代码和本机部署材料不在同一个 Git 根目录。**

| 位置 | 用途 |
| --- | --- |
| `sub2api-auth-v030/docs/GATE_USDT_CN.md` | 本文；后续沿用此文件更新状态。[支付系统配置指南](PAYMENT_CN.md) 已指向此处 |
| `sub2api-ola/gate-usdt.env` | 独立部署配置，含完整收款地址与密钥文件路径，不含真实密钥。当前地址指纹 `TU9eKm…U61mQ4`，核对时必须比较完整地址，不能只看首尾 |
| `usdt/微信图片_20261220060541_56_111.jpg` | 用户原始收款图，仅供离线比对。原图 SHA-256：`c5af579bb86ac07e5ef6e9977361c9ba40851f6e4e2500bd824b5a0f48bfd0b9` |
| `sub2api-ola/sub2api.service`、`sub2api-ola/DEPLOY.md` | 本机留存的 systemd 服务定义、历史部署及备份记录。读记录不能代替核查现役 |

**发布前先保护现有功能。** 工作区另有客服入口 `CustomerSupportPopover.vue` 及 `service.jpg`、`after-sales.jpg` 变更。不要把它们误算为本次支付改动，也不能基于旧提交直接构建导致已上线的客服入口回退。核对当前发布基线后，在隔离目录组装和构建，逐项检查新增文件；单独导出 `git diff` 会漏掉未跟踪文件。

## 2. 为什么不能直接套用 SalpX

原后台可以把 `usdt_trc20` 映射到易支付上游的自定义渠道码。这只说明可以交给已开通该渠道的服务商代收，**不能**凭此认定能查 Gate 账户到账。普通易支付在本站按人民币下单，通用订单的 `pay_amount` 只存两位小数，不能保留六位 USDT 识别金额。

| 决策 | SalpX V1 参考经验 | Usmanta v2 本次实现 |
| --- | --- | --- |
| 收款归属 | Gate 账户直收，按充值流水匹配 | 使用本站独立地址；不接 Gate Pay，不与 SalpX 共用地址或相互认领流水 |
| 换算 | 1 USDT 对应 6.7 个 SalpX 充值单位 | **1 USDT 基础金额 = 1 USD 站内余额**。不套用 6.7、人民币倍率、赠金、折扣、普通手续费或邀请返利 |
| 金额匹配 | 参考站有过微量多付和少付案例 | 本地默认 `exact`；可显式设置 `bounded`。容差随订单冻结，改配置不能补救旧单 |
| 凭据 | 参考站有专用加密配置 | 本站用服务端密钥文件或秘密管理器，不经过普通支付服务商的明文 JSON 配置，不在前端录入 |
| 入账与报表 | 参考站的额度、日志和财务报表使用另一套模型 | 本站写美元余额、累计充值、已使用充值记录和支付审计。USDT 单独查账，不计入普通支付报表 |

参考资料：`SalpX-USDT接入经验与发布交接-2026-12-09.md`。其中的生产版本、地址、权限、历史补单授权及发布指令只属于 SalpX，不能用于本站。

## 3. 用户实际支付流程

1. 用户登录后进入 `/purchase`，选择 **USDT 余额**，输入要增加的整数 USD。切换选项不会建单；只有点击创建才发起请求。
2. 后端检查支付开关、额度范围、近期对账心跳、Gate 的 USDT/TRX 充值开放状态及唯一收款地址。地址必须与本地固定地址逐字符一致，不回退到默认链地址。
3. 订单冻结美元额度、识别尾数、容差、地址与有效期。应付 USDT 用整数微单位保存，页面显示完整六位小数，金额和地址可分别复制。
4. **二维码只编码地址。** 用户仍需手动选择 TRON（TRC20），按订单精确金额转账，手续费另付。转出平台不支持所需精度时不要转账，不能自行截尾或向下取整。
5. 后端每分钟核对 Gate 私有充值流水；页面约每 5 秒查本站订单，不直接访问 Gate。只有服务端返回 `COMPLETED` 才显示到账并刷新余额。恢复未过期订单时先查本人详情；缺地址、错误网络、金额格式异常、过期或复核中都不展示可扫码付款的指引。
6. 用户从 `/orders`、管理员从 `/admin/orders` 的 USDT 页签查看记录。金额不符且无法唯一归属的流水可能只在回执表中，订单列表不是全部 Gate 到账清单。

### 金额示例（虚构，不是付款指令）

假设充值 `10 USD`，随机识别尾数为 `12,345` 微 USDT：

```text
冻结额度 credit_usd = 10 USD
应付 pay_micros     = 10 × 1,000,000 + 12,345 = 10,012,345
页面应付            = 10.012345 USDT
成功后余额增量      = 10 USD，不计尾数
```

下表假设其他条件都满足，且候选订单唯一：

| Gate 实收 USDT | 相对报价 | `exact` | `bounded` |
| --- | ---: | --- | --- |
| `10.012345` | 0 微 | 可入账 | 可入账 |
| `10.012344` | 少 1 微 | 不入账 | 不入账 |
| `10.012445` | 多 100 微 | 不入账 | 可入账 |
| `10.012446` | 多 101 微 | 不入账 | 不入账 |

- 识别尾数 `0.000001–0.099999 USDT` 与容差是两件事。`bounded` 仅允许多付 `0–0.000100 USDT`，不接受少付。除明确的 `bounded` 外均按精确匹配；没有独立 `observe` 模式。
- Gate 返回金额按十进制原文解析，允许多余末尾零，不舍入超过六位的有效小数；零、负数、科学计数法和溢出均无效。
- 单笔 `1–100000` 整数 USD，再与后台最低、最高及有效日限额取交集。收款截图显示的 `0.01 USDT` 是 Gate 最低充值额，**不是本站最低建单额**。
- 每人最多一张有效待付单。相同金额、相同地址的重试返回原单；不同金额返回 `409 GATE_USDT_PENDING`。滚动 24 小时最多建 12 单；若后台有日限额，按其数值单独限制 USDT 建单美元总额，**已过期订单仍占用当期额度**。
- 用户行锁防止并发绕过限额。同一美元面额分配报价时串行检查，避免与同地址未到期报价相距不超过 100 微；历史应付金额由数据库唯一约束永久保留，不能通过删单释放尾数。

## 4. 后端怎样确认到账

### 4.1 读取和匹配

固定请求源站 `https://api.gateio.ws`。以下为当前实现使用的只读接口，不是对 Gate 最新文档或真实账户权限的在线验证。

| 请求 | 用途 | 发送账户凭据 |
| --- | --- | --- |
| `GET /api/v4/spot/currencies/USDT` | 验证唯一可充值的 `TRX` 链 | 否 |
| `GET /api/v4/wallet/deposit_address?currency=USDT` | 取多链列表中唯一可用的 TRON 主网地址，校验 Base58Check | 是 |
| `GET /api/v4/wallet/deposits` | 读取账户私有充值记录，保留金额原文及 Unix 秒时间 | 是 |

私有请求对实际发送的查询串做 HMAC-SHA512 签名。单请求超时 10 秒、响应上限 1 MiB、不跟随重定向。流水按 30 天拆窗，每页 100 条、总计最多 1000 页；重复整页或任一页失败都不使用部分结果。不要记录请求头、凭据或完整私有响应。

自动入账须同时满足：`USDT / TRX / DONE`、地址大小写完全一致、金额满足建单时冻结的容差、只有一个归属候选、有效期内发生、TxID 为尚未认领的 64 位十六进制串、用户有效且无人工加款风险。**已完成订单仍参与归属判断**，避免二次转账被分给邻近金额的新订单。

### 4.2 时间、扫描与事务

- 有效期 15 分钟，按 Gate 流水时间判断：`created_at <= deposit_at < expires_at`。创建秒可计，到期秒不计。即使订单已显示 `EXPIRED`，实际按时到账的流水仍可补记。
- **先查到迟付，后查到按时付款**：同一订单如果先出现 `LATE`，下一轮才发现另一笔时间有效、符合其余条件的交易，允许后者入账一次；原迟付回执仍保留。其他复核原因不这样自动放行。
- 独立扫描器启动即跑一轮，此后每分钟一次，单轮上限 50 秒。PostgreSQL 事务级 `pg_try_advisory_xact_lock` 保证同一库内只有一个实例扫描；轮次锁与每笔入账使用不同连接，连接池至少需两个可用连接。**跨库、跨站不共享此锁。**
- 首次回查约 72 小时；后续从上次成功扫描的时间再往前 72 小时查询，以覆盖延迟确认和停机缺口。一次扫描可能包含多笔独立事务。某笔失败不撤销已成功的其他笔，但本轮不推进心跳，下轮重试。
- 每笔在同一事务内认领小写 TxID、记录实收和到账时间、更新订单、增量写入 `users.balance` 与 `users.total_recharged`、插入 `redeem_codes` 已使用记录及 `payment_audit_logs` 审计。任何一步失败均回滚，提交后才失效用户缓存。**不能再拿已使用记录去兑换一次。**
- 人工调账也改为余额与调账流水同事务提交。扫描器锁用户行后，检查自建单起是否有正向、已使用的 `admin_balance` 记录，或备注含本单号的正向 `balance` 记录。命中转人工，其他原因的加款也可能触发；它不是人工结单工具。

## 5. 代码、数据和接口索引

| 入口 | 重点 |
| --- | --- |
| [Gate 只读客户端](../backend/internal/payment/gatewallet/client.go) | 固定源站、签名、地址、分页、状态过滤 |
| [配置与金额解析](../backend/internal/service/gate_usdt.go) · [订单服务](../backend/internal/service/gate_usdt_orders.go) | 开关、美元限额、整数报价、用户隔离、状态推导 |
| [扫描启动](../backend/internal/service/payment_order_expiry_service.go) · [对账与入账](../backend/internal/service/gate_usdt_reconcile.go) | 扫描互斥、认领、复核、入账及缓存失效 |
| [人工调账](../backend/internal/service/admin_user.go) · [充值记录仓储](../backend/internal/repository/redeem_code_repo.go) | 管理员调账流水必须使用同一事务 |
| [数据库迁移 255](../backend/migrations/255_gate_usdt.sql) | `gate_usdt_orders` 专用订单、`gate_usdt_receipts` 交易回执、`gate_usdt_scan_state` 按地址记录成功心跳 |
| [路由](../backend/internal/server/routes/payment.go) · [用户处理器](../backend/internal/handler/gate_usdt.go) · [管理处理器](../backend/internal/handler/admin/gate_usdt.go) | 用户身份、严格入参、管理端只读范围 |
| [充值页](../frontend/src/views/user/PaymentView.vue) · [付款面板](../frontend/src/components/payment/GateUSDTPanel.vue) · [请求封装](../frontend/src/api/gateUsdt.ts) | `?tab=gate-usdt`、恢复待付单、二维码、倒计时、轮询 |
| [本人订单](../frontend/src/views/user/UserOrdersView.vue) · [管理订单](../frontend/src/views/admin/orders/AdminOrdersView.vue) · [共用表格](../frontend/src/components/payment/GateUSDTOrderTable.vue) | 独立分页、状态筛选、实收、到账时间与复核线索 |

| 接口 | 权限和约定 |
| --- | --- |
| `GET /api/v1/payment/checkout-info` | 登录。返回 `gate_usdt_enabled`、`gate_usdt_min`、`gate_usdt_max`。**入口可见只说明配置允许展示**，仍须通过建单时的心跳、链状态和地址检查 |
| `POST /api/v1/payment/gate-usdt/orders` | 登录。仅接受形如 `{"amount":10}` 的正整数对象，最大 16 KiB。拒绝额外或重复字段、多份 JSON、小数及代传用户身份 |
| `GET /api/v1/payment/gate-usdt/orders/:trade_no` | 仅本人，单号 `gu_` 加 32 位小写十六进制字符。停收、心跳失效或固定地址不符时隐藏待付地址 |
| `GET /api/v1/payment/gate-usdt/orders` | 本人分页；列表不含收款地址、用户 ID 或内部复核线索 |
| `GET /api/v1/admin/payment/gate-usdt/orders` | 管理员只读，可按正整数 `user_id` 过滤。受限管理密钥须单独授予 `payment.gate_usdt.read`，旧 `payment.read` 不自动获得权限 |

列表参数：`page`、`page_size`（1–100）、`status`。订单表**没有 `status` 列**，查询时依次判定：有 `completed_at` 为 `COMPLETED`，有 `review_tx_id` 为 `REVIEW`，已到期为 `EXPIRED`，否则为 `PENDING`。没有公开支付回调、客户端确认入账、通用补单或退款入口。

## 6. 发布前检查与安全启用

### 6.1 服务端配置

当前本地模板如下。完整地址只从受控部署配置读取，下面的占位符不能直接用于生产。

```ini
GATE_USDT_ENABLED=false
GATE_USDT_SCAN_ONLY=false
GATE_USDT_MATCH_MODE=exact
GATE_USDT_ADDRESS=<已独立核对的TRON主网地址>
GATE_USDT_API_KEY_FILE=/etc/sub2api/gate-usdt/api-key
GATE_USDT_SECRET_FILE=/etc/sub2api/gate-usdt/secret
```

- 只申请读取充值地址和充值记录所需的最小钱包权限，限制服务出口 IP。**不要开通交易、划转、提现或任何写权限，不需要钱包私钥。** 密钥由授权运维人员置入两个仅服务账户可读的受保护文件；不要发送到对话、仓库、截图或发布包。
- 也可由秘密管理器注入 `GATE_USDT_API_KEY`、`GATE_USDT_SECRET`。每个值在直接变量和 `_FILE` 二选一，同时设置会拒绝加载。核对服务器时钟、出口 IP、HTTPS 连通性和文件读取权限。
- 本机 systemd 定义已有 `EnvironmentFile=/opt/sub2api/.env`。先核对实际服务定义；可在 drop-in 中另加 `EnvironmentFile=/etc/sub2api/gate-usdt.env`，或只把新增键合并到原环境。**不要覆盖主环境文件。** 修改单元定义需重载 systemd；地址、密钥和开关由进程启动读取，按批准的窗口重启后才生效。

| `ENABLED` | `SCAN_ONLY` | 接新单 | 扫描及入账 |
| --- | --- | --- | --- |
| `false` | `false` | 否 | 否。本地配置当前值 |
| `false` 或 `true` | `true` | 否 | 是，前提是配置有效。**仍会写入回执并给符合条件的旧单增加余额** |
| `true` | `false` | 通过全部检查才可 | 是，前提是配置有效 |

表头省略前缀 `GATE_USDT_`。`SCAN_ONLY` 是停接新单，不是只读演练。后台关闭普通支付总开关或禁止余额充值也不等于停止扫描。

### 6.2 按顺序验收，任何一步不符合就暂停

- [ ] **确认基线与权限。** 核对线上版本、前端入口、当前未提交变更、数据库备份及可回退制品。确认专用地址归属和独立使用；没有部署或资金操作授权时，到此为止。
- [ ] **在机外构建。** 先构建本次前端，再打包含新静态资源的 Go 程序，不能把旧的嵌入资源当新页面。若前后端分开发，先后端再前端。记录制品版本与摘要。
- [ ] **双开关关闭发布。** 确认原迁移机制已执行 `255_gate_usdt.sql`，三张表及唯一约束存在。检查原有登录、客服入口、普通支付、订阅和订单功能；不要由此宣布 USDT 已开通。
- [ ] **在授权环境停收验证。** 先核实历史订单，明确允许写回执、处置旧单后，才用 `SCAN_ONLY=true`。确认连续两轮心跳推进，检查异常回执。心跳仅证明流水查询及处理已完成，不证明地址接口、链开放状态或实款到账。
- [ ] **授权开放建单。** 后台支付总开关开启、余额充值未禁用；设 `ENABLED=true`、`SCAN_ONLY=false`，首发保持 `exact`。用受控测试账户建一单，核对 Gate 实际地址、页面完整地址和二维码解码内容，三者必须一致。确认网络、应付小数、美元额度及到期时间；不一致立即停收。
- [ ] **另行授权小额实款。** 只按新订单转账一次。核对私有 `DONE` 流水、订单、交易回执、余额增量、充值记录、支付审计及两端账单；等下一轮重扫确认不重复。没有真实证据不得把本项标记完成。

## 7. 故障排查与人工复核

**已转账但未到账：先让用户停止重复付款。** 查本人订单号和应付六位金额，再在授权环境比对 Gate 私有流水的币种、链、完整地址、实际金额、时间、状态及 TxID。用户截图、公开浏览器记录和“我已付款”不能作为加款依据。没有查到私有流水时应写“Gate 到账尚未核实”。

| 现象 | 先核对什么 | 处理边界 |
| --- | --- | --- |
| 无入口或 `403 GATE_USDT_DISABLED` | 进程加载的开关、密钥文件可读性、地址校验、支付总开关、余额充值及上下限 | 不打印密钥，不靠前端强开 |
| 有入口但 `503 GATE_USDT_UNAVAILABLE` | 当前地址心跳是否在最近 3 分钟内、链是否开放、地址是否唯一且一致、报价是否分配成功 | 不跳过校验，不改用其他链或默认地址 |
| `409 GATE_USDT_PENDING` / `429 GATE_USDT_LIMIT` | 恢复原单；检查 24 小时内的全部建单数和额度 | 不连续重试、不删过期单 |
| `UNMATCHED` / `AMBIGUOUS` | 是否截掉尾数、扣除手续费、超出容差、时间不符或存在多个候选 | 不自动归属，可能没有关联订单；不得要求再转一笔差额，系统不会自动合并两笔 |
| `LATE` / `SECOND_TRANSFER` | 先看流水发生时间，再查原订单是否已结清及是否存在第二个 TxID | 迟付与重复转账不自动加额，保留回执 |
| `DEP_CREDITED` / `IN_REVIEW` | 查原始回执和此前的复核原因 | 首次已记为复核的 TxID 不会因之后变为 `DONE` 自动再认领；不能等重扫代替处理 |
| `MANUAL_CREDIT` / `USER_INACTIVE` | 查用户状态、建单后管理员加款、备注含本单号的正向充值及审计 | 先核实是否已人工加款。禁止只加余额不结单，也不能用其他用户的旧授权补款 |
| 订单完成但余额显示旧值 | 先核对数据库入账记录、后续消费，再查缓存和客户端刷新 | 不能通过第二次入账刷新页面 |

**回执表不是 Gate 全量流水。** 仅处理固定地址、USDT/TRX、`DONE` 或 `DEP_CREDITED`、有效金额和 TxID 的记录。不符合条件的记录可能根本没有入表。同一 TxID 归一化为小写后只取首次已提交的回执；数据库事务回滚才允许下轮重试。异常回执是历史证据，不等于当前未处置数量。

### 授权只读核对 SQL（PostgreSQL）

以下只读查询不接触 API 凭据。第三条查已完成订单的账务一致性，返回行是待核查项，不是补款清单。不要在共享渠道粘贴完整用户信息或交易标识。

```sql
BEGIN READ ONLY;

-- 对照当前配置的地址尾号；无行、未来时间或超过三分钟均需排查。
SELECT right(address, 6) AS address_suffix, last_success_at,
       now() - last_success_at AS lag
FROM gate_usdt_scan_state;

-- 区分实收 USDT 和站内 USD，不能混加；按需另加时间范围。
SELECT outcome, count(*) AS receipts,
       sum(paid_micros) / 1000000::numeric AS received_usdt
FROM gate_usdt_receipts GROUP BY outcome ORDER BY outcome;

SELECT right(o.trade_no, 8) AS order_suffix, right(o.tx_id, 8) AS tx_suffix,
       o.credit_usd, o.paid_micros, r.outcome
FROM gate_usdt_orders AS o
LEFT JOIN gate_usdt_receipts AS r ON r.tx_id = o.tx_id
WHERE o.completed_at IS NOT NULL AND (
    r.outcome IS DISTINCT FROM 'COMPLETED'
    OR r.trade_no IS DISTINCT FROM o.trade_no
    OR r.paid_micros IS DISTINCT FROM o.paid_micros
    OR r.deposit_at IS DISTINCT FROM o.paid_at
    OR NOT EXISTS (
        SELECT 1 FROM redeem_codes AS c
        WHERE c.code = substr(o.trade_no, 4) AND c.used_by = o.user_id
          AND c.type = 'balance' AND c.status = 'used' AND c.value = o.credit_usd
    )
    OR (SELECT count(*) FROM payment_audit_logs AS a
        WHERE a.order_id = o.trade_no AND a.action = 'GATE_USDT_CREDITED') <> 1
);

SELECT count(*) AS settled, coalesce(sum(paid_micros), 0) / 1000000::numeric AS received_usdt,
       coalesce(sum(credit_usd), 0) AS credited_usd
FROM gate_usdt_orders WHERE completed_at IS NOT NULL AND paid_at IS NOT NULL;

COMMIT;
```

### 停收和回退

- 只停新单：设 `GATE_USDT_SCAN_ONLY=true`，在批准的窗口使配置生效。保留原地址和只读凭据，待在途及异常流水核对完毕。付款渠道异常时提醒用户停止转账。
- 必须停止一切自动入账：**两个开关都设为 `false`**，确认各实例均已生效，记录最后成功扫描时间。后台停止扫描不能阻止用户向已知链上地址转账。
- 回退仅切换程序、配套前端和配置。保留订单、回执、心跳、余额和审计，不回灌旧业务库。切换地址前清点旧地址未结单；新地址的扫描器不会替旧地址继续核账。

## 8. 本次验证证据与复跑方式

下表是 2026-12-20 本地开发时的记录，测试数据为虚构数据，不能作为真实到账或生产发布收据。

| 验证 | 结果与经验 |
| --- | --- |
| [只读 API 模拟](../backend/internal/payment/gatewallet/client_test.go) | 离线验证签名、唯一地址和链状态、分页、时间及错误脱敏。不能只看 HTTP 成功，也不能在后续页失败时拿前几页入账 |
| [临时 PostgreSQL](../backend/internal/service/gate_usdt_postgres_test.go) | PostgreSQL 16.15，18 个子场景通过。包括 8 路并发同额建单、TxID 大小写重放、跨单复用、少付、容差上界、已完成邻单、迟付和扫描延迟、手工加款、审计失败整笔回滚及重试、扫描锁互斥。只加载测试所需迁移，不等于完整生产升级 |
| [管理员调账故障注入](../backend/internal/repository/gate_usdt_adjustment_test.go) | SQLite 测试驱动最初缺少 PostgreSQL 的 `NOW()`，补齐测试时钟后通过。强制流水写入失败时余额不变，恢复后仅写一次。此测试不代替 PostgreSQL 并发验证 |
| [路由权限](../backend/internal/server/routes/gate_usdt_test.go)及后端回归 | 验证用户、管理员鉴权边界、无公开回调/通用补单路径；支付、退款、调账、迁移相关回归及 `go vet` 通过 |
| [付款面板](../frontend/src/components/payment/__tests__/GateUSDTPanel.spec.ts)及前端回归 | 16 个测试文件共 148 项通过，`vue-tsc --noEmit` 和相关文件 ESLint 通过。恢复订单需等画布挂载再生成二维码；小数输入要拒绝而不是截断 |
| 浏览器与二维码 | 离线 Chromium 用模拟数据检查 320、390、1024 px 和暗色模式；修复窄屏订单号挤出状态标签后复测无横向溢出。另用二维码库读取本地配置生成二维码，离线解码与用户原图一致 |

在仓库 `backend/` 下运行。需要 `initdb`、`pg_ctl` 和非 root 用户。测试会创建临时数据库，使用私有 Unix 套接字，不使用项目数据库。**必须设置 `GATE_USDT_TEST_POSTGRES=1`，否则 PostgreSQL 测试会跳过。** 以下命令假定本机已缓存 Go 依赖。

```sh
TMPDIR=/tmp GATE_USDT_TEST_POSTGRES=1 GOPROXY=off go test -mod=readonly -count=1 -v -run GateUSDT \
  ./internal/service ./internal/repository ./internal/server/routes ./internal/handler ./internal/handler/admin
GOPROXY=off go test -mod=readonly -count=1 ./internal/payment/gatewallet ./internal/pkg/adminaccess ./migrations
GOPROXY=off go test -mod=readonly -tags=unit -count=1 \
  -run 'AdminService_UpdateUserBalance|[Pp]ayment|Recharge|EasyPay|Refund|ReconcilePending' \
  ./internal/service ./internal/repository ./internal/handler ./internal/handler/admin ./internal/server/routes
```

在仓库 `frontend/` 下运行：

```sh
node_modules/.bin/vitest run src/components/payment/ src/views/user/__tests__/PaymentView.spec.ts \
  src/views/user/__tests__/UserOrdersView.filters.spec.ts src/i18n/__tests__/localeKeyCompleteness.spec.ts
node_modules/.bin/vue-tsc --noEmit
```

## 9. 下一次交接需要补的证据

发布或实款测试后，在本文顶部同步更新当前停点，并在此追加一条记录。未核实的项目写“待验证”，不要引用 SalpX 的历史数据代填。

| 项目 | 本次状态 / 下次记录内容 |
| --- | --- |
| 时间、操作人、授权范围 | 待发布时记录，注明时区；部署、实款、补款分别授权 |
| 源码和制品 | 待记录 USDT 提交、程序与前端摘要、上线前备份位置 |
| 生产验收 | 待记录迁移结果、开关、匹配模式、地址尾号、连续两轮心跳和原有渠道回归 |
| 首笔实款 | 待记录订单及 TxID 尾号、应付与实收 USDT、入账 USD、充值记录和审计数量、重扫结果 |
| 异常和回退 | 待记录异常原因、处置依据、遗留事项和实际回退结果；不记录任何密钥 |
