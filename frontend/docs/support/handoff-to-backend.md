# 📋 后端作业单 · 客服系统接入（可直接复制给后端同学）

> 发消息时保留 Markdown 格式即可；或者直接把 docs/support/ 整个目录发过去。

---

## 📬 消息正文（可发 IM / 邮件 / Issue）

> **@后端同学** 客服系统前端已经写完并合进 `feat/v1.7a-session-anchor-landing` 分支，缺后端配合联调。
> 工作量预估 3-5 天，具体任务书和 Go 骨架见仓库 `sub2api-auth-v030/frontend/docs/support/` 目录。
>
> **要做的事（三件）**：
>
> 1. **数据库迁移**
>    - `users.role` 枚举扩加 `'support'`（SQL 和 ent schema 示例见 `backend-implementation.md § 2.1`）
>    - 新增 4 张表：`support_feedback`, `support_feedback_reply`, `support_session`, `support_message`（完整 DDL 见 § 2.2，可直接贴到 migration 文件）
>
> 2. **17 个 REST + 2 个 WebSocket**
>    - 用户侧 7 个 REST（反馈增删查改 + 上传 + 坐席状态 + FAQ）
>    - 管理端 10 个 REST（工单列表/详情/回复/PATCH/bulk + 会话列表/详情/claim/transfer/close + 坐席名单）
>    - 用户 WS `/ws/support`、坐席 WS `/ws/support/staff`
>    - 完整契约见 `api-contract.md` + `api-contract-admin.md`
>    - **可直接起手的 Go 骨架**：`backend-skeleton.go`（Gin handler + Repo 接口 + Hub 事件总线，约 400 行，拆到 6 个真实文件里即可）
>
> 3. **中间件 + Markdown 渲染 + 速率限制**
>    - 新增 `middleware.RequireSupportStaff()`（允许 role=admin 或 role=support，代码见 § 4）
>    - 工单回复要服务端渲染 Markdown：goldmark + bluemonday，代码片段见 § 7
>    - 速率限制对齐前端预期，见 § 8
>
> **推荐开发顺序**（见 § 11）：
> - D1：migration + 用户侧 7 REST → 前端反馈侧可联调
> - D2：管理端工单 5 REST + Markdown 渲染 + 鉴权
> - D3：用户侧 WebSocket + Hub（事件总线）
> - D4：坐席 WebSocket + 会话 5 REST
> - D5：速率限制 + 审计 + 测试
>
> **联调自检清单**（15 项）：见 § 10，做完对照一遍就能上线。
>
> **问题 / 阻塞点随时 at 我**，前端已经 ready + mock 后端（Node 单文件）可以让你独立开发时对照：
>
> ```bash
> cd sub2api-auth-v030/frontend
> npm i -D ws
> node docs/support/mock-server.mjs
> # 另一个终端：
> VITE_SUPPORT_WS_URL=ws://127.0.0.1:4005/ws/support \
> VITE_SUPPORT_STAFF_WS_URL=ws://127.0.0.1:4005/ws/support/staff \
> npm run dev
> ```
>
> **前端 commit**：`6020e24bc`（已 push 到 `origin feat/v1.7a-session-anchor-landing`）
>
> **数据库 DDL 预览**（完整版在 doc 里）：
>
> ```sql
> ALTER TABLE users MODIFY COLUMN role ENUM('admin','user','support') NOT NULL DEFAULT 'user';
> CREATE TABLE support_feedback ( ... );
> CREATE TABLE support_feedback_reply ( ... );
> CREATE TABLE support_session ( ... );
> CREATE TABLE support_message ( ... );
> ```

---

## 📎 要传给后端的 4 个文件（都在 `sub2api-auth-v030/frontend/docs/support/` 下）

| 文件 | 角色 | 一句话 |
|---|---|---|
| `backend-implementation.md` | 作业单 | 读这一个文件就够了，含 DDL / 路由挂载 / Markdown 清洗 / 速率限制 / Hub 架构 / 自检清单 |
| `backend-skeleton.go` | 代码骨架 | 可直接拆到 6 个文件的 Go handler（17 个 REST + Repo 接口） |
| `api-contract.md` | 用户侧契约 | 7 个 REST + 用户 WS 协议帧 |
| `api-contract-admin.md` | 管理端契约 | 10 个 REST + 坐席 WS 协议帧 |
| `mock-server.mjs`（可选） | mock | 让后端同学能"对着跑的参考实现" |

---

## 🚦 等后端做完后，我需要做的 3 件事

1. 在预发环境接入真后端，验证所有自检清单（15 项）
2. `pnpm build` 产物（已验证能过，17.62s，产物在 `backend/internal/web/dist/`）
3. 灰度：先开给 admin 账号验证一轮，再全量

> 作者（zhang）：收到后端排期后告诉我，前端我盯着联调。
