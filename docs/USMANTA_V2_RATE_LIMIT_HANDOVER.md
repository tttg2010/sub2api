# USMANTA V2｜账户池限流与防扩散 · 经验交接

**适用范围：** MantAPI V2 的 Anthropic 转发链路。**交接日期：** 2026-12-21。**读者：** 值班、后端和发布负责人。本文时间均为北京时间（UTC+8），SQL 明示使用 UTC。

> **先判断哪一层出了问题，再决定是否换账户。** 如果上游明确拒绝的是请求的长上下文，换账户不会缩短输入。应提示客户缩短会话，不能把上游给出的月初时间写成整户停用期限。

**本次已恢复。** 15:52 验收时，84 个启用账户全部满足整户调度条件，整户冷却和未来窗口均为 0。一个真实短请求命中刚恢复的账户并返回 `OK`。这不是 84 个账户逐一实测，也不代表每个模型、每种上下文长度都可用。

## 1. 再次出现大面积 429：先做这四步

1. **停止放大。** 若同一请求在多个账户反复失败，先暂停对应客户端的原样重试。记录开始时间、分组、模型、入口和请求标识，不复制密钥、请求正文或整份账户记录。不要先重启，重启会清空进程内的保护计数。
2. **分别统计请求、尝试和账户。** 先数客户端请求，再展开 `ops_error_logs.upstream_errors` 统计上游尝试数和去重账户数。只看最终 HTTP 状态或最后一个 `account_id`，会漏掉前面的换号。
3. **判断拒绝范围。** 对照下表核实上游消息、错误详情、独立窗口是否确实耗尽。大量账户的重置时间相同只是排查线索，不能单凭它解封。
4. **先修转发，再恢复状态。** 如果同一问题仍在换号，先核对运行版本、阻断问题请求。只有能逐户匹配错误和写入时间，才进入第 5 节。证据不全、存在新限制或无法留备份，停止写操作。

| 看到的信号 | 判断与动作 | 不要做 |
|---|---|---|
| `Usage credits are required for long context requests.`，且没有相反的额度证据 | 请求过长且无相应积分权限。缩短历史、分段或新建会话；修复后通常返回 400 | 原样重试、自动换号、擅自开启付费 |
| 5h／7d 独立窗口明确耗尽，且重置时间有效 | 真实账户额度限制。保留相应窗口，等待恢复 | 因为同时看到积分错误就清掉真实窗口 |
| 仅 Fable 的 `7d_oi` 耗尽或该模型需要积分 | 核对模型限制，让其他有权限的模型继续使用 | 把所有 `credits_required` 都归为本次错误 |
| 多账户同时出现 401、403、529、5xx 或传输异常 | 分别核查凭据、权限、过载或公共网络依赖；看是否已触发分组保护 | 用换遍账户的办法验证故障范围 |
| 页面仍黄，但数据库已清除整户限制 | 检查调度事件、Redis 两类记录、窗口及页面刷新时间 | 清空 Redis，或重复执行全池恢复 |

**客服可直接回复：** “这次请求的上下文超出了当前可用范围。请新建会话，只保留必要的历史内容，或把材料分段提交。原样重试不会缩短上下文。” 只有确认首行条件时才用这段话。

## 2. 这次为什么 9 个请求会影响 84 个账户

2026-12-21 13:48:22–13:54:28，同一调用方通过 Chat Completions 和 Messages 发出 9 个请求，涉及 Opus 4.6 与 Sonnet 4.6。旧网关把 429 同时当成“账户该冷却”和“应该换号”的依据。每个请求最多尝试了 11 个账户，合计 **86 次上游拒绝、84 个不同账户**。其中 75 个是 OAuth，9 个是 Setup Token。

- **上游证据：** 86 次消息都指向长上下文积分。19 次有结构化详情，均为 `credits_required`、`org_level_disabled`、`exhausted_included_allowance=false`；其余 67 次只记录了错误消息。
- **本地误判：** 旧逻辑采用 `anthropic-ratelimit-unified-reset`，写入 **2027-01-01 08:00** 的整户恢复时间，又反推了一个尚未开始的 5 小时窗口。页面根据 `rate_limit_reset_at` 显示“10 天 17 小时”，不是前端自行设置了停用期限。
- **为什么只清了 47 个：** 事故期间 84 个账户都曾写入限制。排查时先后观察到 80、79 个仍在冷却；后台测试和正常请求继续改变状态。事务执行时仅 47 个仍符合整户误标条件，另外 3 个已无冷却却残留虚假窗口。**共改 50 行，清 47 个冷却、50 个窗口，不能相加算成 97 个账户。**

| 时间 | 已核验的事实 |
|---|---|
| 15:48:59 | 无在途请求时切换程序，进程哈希、健康检查、登录页和静态入口通过 |
| 15:49:38 | 定向恢复事务提交，产生调度事件 `250397`；7 个受影响账户的独立模型限制和原停用的 1 个账户未改 |
| 15:50 | 组 12 的 `mixed`、`single`、`forced` 快照均为 84 个成员；完整、精简缓存与数据库逐户核对一致 |
| 15:51:58 起 | 管理员诊断短请求命中本次解除冷却的账户，Sonnet 5.5 返回 HTTP 200、`OK`，耗时约 2.85 秒 |

## 3. 线上保护规则及其边界

| 保护层 | 触发和恢复 | 对值班人员意味着什么 |
|---|---|---|
| 已知长上下文错误 | Anthropic 429 的 `error.message` 匹配；若有 `error_code`，须为 `credits_required`；`exhausted_included_allowance=true` 不匹配 | 返回 `400 invalid_request_error`，提示缩短输入，不换号。已发送保活时看流内错误帧，不只看 HTTP 200。独立证实的真实窗口仍保留 |
| 原样重放 | 首次收到该 HTTP 错误后，同组、同用户、同模型、相同请求体摘要，5 分钟内本地拒绝 | 不保存请求正文。改了请求体就不是相同摘要；已在途的并发请求不会被撤回 |
| 单请求换号 | 首选账户加最多 2 次换号，配置更严时按更严的执行 | 最多涉及 3 个账户；不等于所有底层网络重试合计最多 3 次 |
| 调用方保护 | 按组、用户、模型、请求体大小档累计；3 个不同账户失败后暂停，通常返回 `503` 和 `Retry-After: 60`。每分钟允许一次试探，同类成功解除；5 分钟无新失败后过期 | 请求体按 **256 KiB** 分档，不是模型 Token 上限。不同入口可共享计数，失败不要求状态码完全相同 |
| 分组保护 | 401、402、403、429、529 等分别计数，其他 5xx 与传输错误共用一类。持续发生同类故障时，最多对 3 个不同账户采取推测性处置；5 分钟无同类故障后退出 | 限制的是账户状态写入，不是全组上游请求总数。无关成功不会重置这项预算；已证实的独立真实额度窗口不受此预算限制 |

**监控位置：** 服务日志查 `anthropic_failure_guard_open`；上游尝试记录的 `reason` 查 `long_context_credits_required`（已识别的请求错误）和 `account_spread_guard`（已阻断扩散）。本地直接拒绝重放时可以没有新的上游尝试。遇到 503，先看 `Retry-After`，不要立即并发重试。

**适用限制：** 当前 V2 是单进程，跨请求计数保存在内存，最多 4,096 个计数项。调用方保护依赖已认证的用户上下文；多实例不共享预算，重启也不会保留。若要扩容，应先把计数、去重和试探放行改为共享原子操作，并补多实例并发测试。保护不能解决上游整体不可用、真实配额耗尽或凭据普遍失效。

## 4. 值班只读查询

以下查询只返回聚合结果。在**已确认的 V2 PostgreSQL 连接**中执行。示例为组 `12`、最近 15 分钟；换环境先核对组号，历史复盘则把时间条件换成事故的 UTC 区间。默认不读取凭据、请求内容和上游详情正文。

```sql
BEGIN READ ONLY;
SET LOCAL statement_timeout = '5s';
SET LOCAL TIME ZONE 'UTC';

-- 账户状态：启用不等于可调度；还要核对模型、配额及并发条件。
SELECT a.status, a.schedulable, count(*) AS accounts,
       count(*) FILTER (WHERE a.rate_limit_reset_at > now()) AS cooling,
       count(*) FILTER (WHERE a.session_window_start > now()) AS future_windows,
       count(*) FILTER (WHERE a.temp_unschedulable_until > now()
                           OR a.overload_until > now()) AS other_blocks,
       min(a.rate_limit_reset_at) FILTER (WHERE a.rate_limit_reset_at > now()) AS first_reset,
       max(a.rate_limit_reset_at) FILTER (WHERE a.rate_limit_reset_at > now()) AS last_reset
FROM accounts a JOIN account_groups g ON g.account_id = a.id
WHERE a.deleted_at IS NULL AND a.platform = 'anthropic' AND g.group_id = 12
GROUP BY a.status, a.schedulable;

-- 拆开每次上游尝试；本查询只统计带尝试链的错误记录，不能当作总请求量。
WITH attempts AS (
  SELECT l.id, l.model, e->>'account_id' AS account_id,
         e->>'upstream_status_code' AS upstream_status,
         CASE WHEN e->>'message' = 'Usage credits are required for long context requests.'
              THEN 'long_context_credits_required'
              ELSE coalesce(nullif(e->>'reason',''), 'other') END AS reason
  FROM ops_error_logs l
  CROSS JOIN LATERAL jsonb_array_elements(
    CASE WHEN jsonb_typeof(l.upstream_errors::jsonb) = 'array'
         THEN l.upstream_errors::jsonb ELSE '[]'::jsonb END
  ) AS e
  WHERE l.group_id = 12 AND l.created_at >= now() - interval '15 minutes'
    AND e->>'platform' = 'anthropic'
)
SELECT model, upstream_status, reason, count(DISTINCT id) AS request_logs,
       count(*) AS attempts, count(DISTINCT account_id) AS accounts
FROM attempts
GROUP BY GROUPING SETS ((model, upstream_status, reason), ())
ORDER BY attempts DESC;
ROLLBACK;
```

第二张表里维度全为空的行是总计。**不要将各行的去重账户数相加**，同一账户可能跨模型出现。若日志被截断或已过保留期，应补查服务日志，不以缺失数据证明没有故障。

## 5. 需要恢复时：只清有证据的字段

**[本次恢复脚本](v2-429-20261221/recover.sql)是事故专用记录，已执行完毕，不能当成日常解封脚本。** 它固定校验实例、时间段、请求日志 `21708–21716` 和 9／86／84 的证据组合。新事故要重新取证、审查条件，不要只改日期或降低校验门槛。

1. **确定范围。** 在同一事务中锁定仍启用、属于目标组、且确实在错误链出现的账户。用当前状态再算一遍，不照搬排查时的数量。预演默认 `ROLLBACK`，但有 `FOR UPDATE`，会短暂锁行，不是普通只读查询。
2. **冷却和窗口分别判断。** 本次仅在重置时间精确相同、`rate_limited_at` 与该户错误相差小于 1 秒时清两个冷却字段。仅对 `rejected` 且起止为 `2026-12-31 19:00 UTC` 至 `2027-01-01 00:00 UTC` 的虚假窗口清三列。已无冷却的账户可单独清该窗口；出现新的冷却则跳过复核。
3. **备份与提交。** 先在权限受限的新目录保存受影响字段、版本时间和恢复时间。行数、版本或保留字段不符即回滚。不要修改启停、凭据、余额、用量、模型限制、过载或临时不可调度状态。不要把后台批量测试当只读检查：测试成功可能同时清理其他运行状态。
4. **刷新调度。** 事务末尾仅对已改 ID 写一条 `account_bulk_changed`，记录事件 ID 并提交。核对 `sched:outbox:watermark` 已越过或等于事件 ID，再看 `sched:meta:rev:anthropic` 是否推进。水位不是唯一证据。
5. **逐项验收。** 比对数据库和 `sched:acc:<id>`、`sched:meta:<id>` 的状态、冷却与窗口字段；只取必要字段，不输出完整 Redis 值。核验目标组快照已就绪、成员集合一致。最后用授权的诊断密钥发一次短请求，确认有输出且命中恢复账户，复查没有产生新误标。禁止向生产重放超长故障负载。

若水位已推进但缓存仍旧，先查事件消费错误及启动重建是否并发。确认异常后只补发受影响 ID 的刷新事件，不清全库、不改水位。若数据库状态正确但业务仍失败，另查模型权限、真实额度、并发和上游连接。

## 6. 下次发布：先确认修复不会丢失

**交接时的首要遗留项：** 本次补丁已在生产运行，开发工作区也有改动，但不是独立 Git 提交。仅按分支 HEAD 构建，或只收集 `git diff` 而遗漏新文件，都可能重新引入事故。发布负责人应先确认完整补丁已纳入待发布版本。

在 `sub2api-auth-v030` 仓库根目录执行以下检查。第一条只列状态；第二条要求关键新增文件已被版本控制，尚未纳入时应停止发布。还要在实际待发提交的干净检出中跑测试，不能只验证本地工作区。

```bash
git status --short -- backend
git ls-files --error-unmatch -- \
  backend/internal/service/anthropic_request_error.go \
  backend/internal/service/anthropic_failure_guard.go \
  backend/internal/service/anthropic_failure_guard_test.go \
  backend/internal/handler/anthropic_failover_budget_test.go
```

```bash
cd backend
go test -mod=readonly -tags unit -short ./internal/service ./internal/handler \
  -run 'TestAnthropic(LongContext|FailureGuard|FailoverBudget|CompatAccountErrorPolicy)|TestHandleUpstreamError_Anthropic|TestGatewayForwardErrorAfterKeepalive' \
  -count=1 -timeout 5m -v
```

| 必查场景 | 验收标准 |
|---|---|
| 同一长上下文错误原样顺序提交 84 次 | 模拟上游调用 1 次，整户冷却 0 次；其余本地拒绝 |
| 未识别 429，只有不合理的远期聚合重置时间 | 同一调用方模拟上游尝试 3 次，不能生成未来 5h 窗口 |
| 84 个不同账户并发报告同类失败 | 保护计数只允许 3 个不同账户进入推测性处置；不把这项断言解释为只发出 3 个网络请求 |
| 真实窗口、普通短请求及更严格配置 | 保留真实 5h／7d 限制；大小档隔离；更严格的换号配置不放宽；成功后恢复该调用方 |

**测试输出必须出现新增用例名**，`no tests to run` 不能算通过。交接时上述最小复测集通过 19 个顶层测试（服务 18、处理器 1）。事故时开发分支扩展回归通过的 232 项是另一组定向测试，不是全仓测试数。

发布前核对运行进程对应的二进制、源码基线和嵌入前端，不按文件名猜版本。备份、校验摘要、确认无在途请求后再切换。若需回滚，先阻断导致事故的流量；**回滚程序不等于重写旧冷却**。旧版本仍有原缺陷，不能无保护恢复原样重试。

## 7. 交接索引

| 要做什么 | 从哪里开始 |
|---|---|
| 核对部署版本、服务端备份位置、完整 SHA-256 和回滚条件 | 线上备份目录记录见事故发布摘要（本次运行产生于工作区 `output/v2-429-20261221/`，不作为源码依赖） |
| 在独立生产基线 `4fafd2a46` 对照全部 14 个文件 | 本次补丁摘要保存在工作区 `output/v2-429-20261221/gateway-hotfix.patch`；构建标识 `4fafd2a46-guard-0a1a0edb` 不是提交号。已有变更的工作区不要重复应用 |
| 查为何返回 400、何时还要写入真实限制 | [长上下文识别](../backend/internal/service/anthropic_request_error.go) · [限流处理](../backend/internal/service/ratelimit_service.go) |
| 查换号上限、跨请求保护和日志标记 | [换号循环](../internal/handler/failover_loop.go) · [故障保护](../internal/service/anthropic_failure_guard.go) |
| 复现、扩展回归或核查调度刷新 | [服务测试](../internal/service/anthropic_failure_guard_test.go) · [换号测试](../internal/handler/anthropic_failover_budget_test.go) · [调度快照消费](../internal/service/scheduler_snapshot_service.go) |
