# v3 生产源码归档恢复（2026-12-25）

## 目的与来源

本提交只把已上线但未被本地 Git 历史覆盖的源码恢复为可追踪基线，不实施新功能、不调整并发数、不部署或重启服务。恢复分支以 `cc76ada84` 为父提交；该提交对应首份生产归档 manifest 的 `original_server_source=/home/feige/build-v3-cc76ada84`。

- 生产发布指针：`/opt/sub2api/CURRENT_RELEASE.json`
- 当前发布 manifest：`/opt/sub2api/releases/20261225-renewal-logs/manifest.json`
- 当前源码归档：`/opt/sub2api/releases/20261225-renewal-logs/source.tar.gz`
- 源码归档 SHA-256：`578f7080776839a2059506862b32a9974c207fbb16c8e848d39ac712e03b9763`
- 当前 worker 二进制 SHA-256：`593ac2d4ba22fb75884fc4ca682d394caad37b90dacff7f5135a501e7ba82142`
- 本地输入：工作区 `output/image-tier-v032/production-snapshot/source`。
- 实测当前 worker PID 139022，启动于 2026-12-25 03:06:05 UTC；`/proc/139022/exe` 与磁盘二进制哈希相同。
- MainPID 126237 是 graceful master，仍运行旧 inode（哈希 `3d2f93c88d970488c9cac13431a4cdae646e97665d9601b7ab3d62ae7a696ca0`），不能用 master 启动时间判断请求 worker 的版本。
- 两个二进制都没有 `vcs.revision`；版本字符串 `commit: unknown` 不能用作 Git 祖先证据。这里建立的是 manifest/哈希与源码内容的映射，不声称重建二进制可逐字节复现。

## 恢复范围

相对 `cc76ada84` 恢复 56 个文件：35 个修改、21 个新增，逐字节来自归档。

1. graceful master/worker 重载与生命周期修复。
2. 代理佣金结算事务化、runner 生命周期及相应测试。
3. Claude 5.6 / Opus 5.5 sampling 参数兼容、Anthropic failure guard 重复失败处理、多条网关与协议转换路径。
4. 检查账号前续期 token、后台续期仅处理可调度账号的配置支持。
5. OAuth 续期日志存储、API、管理页、路由、中英文本、测试与迁移 `259_oauth_renewal_logs.sql`。
6. 使用记录前端显示修正。
7. `frontend/pnpm-lock.yaml` 构建环境造成的既有差异也忠实恢复，包括 overrides 消失及部分依赖版本变化；本次未执行包安装或重新生成锁文件，不把这些变化描述为新优化。

迁移 259 仅新增两张表与索引（`IF NOT EXISTS`）；其已存在于线上归档，本次未执行迁移。没有修改生产配置、数据库或账号数据，也没有调整代码并发数。

## 精确排除与保留

完整的逐文件排除清单见 `PRODUCTION-RECOVERY-20261225.json`，不使用对源码目录的宽泛排除。

- 排除 `backend/internal/web/dist/` 下 321 个构建文件。
- 排除根目录 `SHA256`。
- 排除 `frontend/tsconfig.node.tsbuildinfo`、`frontend/tsconfig.tsbuildinfo`。
- 排除 `frontend/vite.config.js`、`frontend/vite.config.d.ts`。
- 共排除归档文件 326 个。
- 归档未包含的 `deploy/.env.example` 与 `openspec/config.yaml` 保留父提交版本；这是归档排除造成的缺失，不视为源码删除。
- 本文和同名 JSON 是新增恢复证据，不来自生产归档。

## 与 1f6cb9aed 的差异必须显式处理

`cc76ada84` 与 `1f6cb9aed` 互不为祖先，共同祖先是 `8774fc41b539b322e0afd2cc4914f50a5b5128b5`。

- `cc76ada84` 一侧包含客户改价 `5afda1013`，生产原始构建目录来源于此分支。
- `1f6cb9aed` 一侧额外包含 `1ef99f175`（佣金构造期注入、默认窗口 60 分钟）与 `1f6cb9aed`（测试入参适配）。
- **当前生产归档没有这些构造期注入改动**：`wire_gen.go` 仍通过两行 `SetAgentCommissionService` 注入；Gateway 构造函数没有佣金服务入参；`ListRecentCommissions` 默认仍为 10 分钟。
- 恢复提交不合并或伪造 `1f6cb9aed` 祖先关系，也不顺手改变线上行为。后续集成需明确决定如何保留这两项历史修复，不能静默用任一旧分支覆盖另一侧功能。

## 验证与限制

- 原始归档 SHA、manifest SHA、正在服务的 worker SHA 已核对。
- 所有未排除归档文件与恢复工作树逐字节一致；双向集合核验仅允许两份保留样例及本次恢复证据文件。
- `git diff --check` 已通过。
- 本次是来源恢复任务，未运行全套测试、未构建、未推送、未部署。后续图片移植须在此基线上重新测试和构建。
