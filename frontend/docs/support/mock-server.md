# Mock 后端使用说明

> 让前端在后端未就绪时也能完整演示 / 本地联调

## 快速启动

```bash
# 在 frontend 目录下
cd sub2api-auth-v030/frontend

# 1. 装 ws 依赖（若尚未装）
npm i -D ws

# 2. 跑 mock 服务（默认端口 4005）
node docs/support/mock-server.mjs
# → listening on http://127.0.0.1:4005

# 3. 另一个终端跑前端，带上 WS 环境变量
VITE_SUPPORT_WS_URL=ws://127.0.0.1:4005/ws/support \
VITE_SUPPORT_STAFF_WS_URL=ws://127.0.0.1:4005/ws/support/staff \
npm run dev
```

## vite 代理

把 `/api/support/*` 和 `/api/admin/support/*` 转发到 mock：

```ts
// vite.config.ts（或已有配置里加这几条）
server: {
  proxy: {
    '/api/support': 'http://127.0.0.1:4005',
    '/api/admin/support': 'http://127.0.0.1:4005',
  }
}
```

## 身份切换（无 JWT，直接拼字符串 token）

Mock 服务识别格式 `user:<id>:<role>:<display>`，通过浏览器的 `localStorage` 塞进去即可：

```js
// 一般用户 Alice
localStorage.setItem('auth_token', 'user:42:user:alice')

// 客服 Lily
localStorage.setItem('auth_token', 'user:3:support:lily')

// 管理员 Zac
localStorage.setItem('auth_token', 'user:1:admin:zac')
```

> 真实环境 `auth_token` 是 JWT；mock 用上述字符串即可，不必改前端代码。

## 已实现的 mock 端点

**用户侧**
- POST `/api/support/feedback`
- GET  `/api/support/feedback/mine`
- GET  `/api/support/feedback/:id`
- POST `/api/support/feedback/:id/read`
- POST `/api/support/upload`（返回假的 picsum 图）
- GET  `/api/support/agent-status`
- GET  `/api/support/faq`
- WS   `/ws/support`（支持 message.send / typing / quick_reply.pick / transfer.human / ping）

**管理端**
- GET   `/api/admin/support/feedback`（过滤 status/type/q/assignee_id=me，返回 counts_by_status）
- GET   `/api/admin/support/feedback/:id`
- POST  `/api/admin/support/feedback/:id/reply`
- PATCH `/api/admin/support/feedback/:id`
- GET   `/api/admin/support/sessions?state=all|waiting|active`
- GET   `/api/admin/support/sessions/:id`
- POST  `/api/admin/support/sessions/:id/claim`
- POST  `/api/admin/support/sessions/:id/transfer`
- POST  `/api/admin/support/sessions/:id/close`
- GET   `/api/admin/support/staff`
- WS    `/ws/support/staff`（支持 message.send / typing / claim / ping）

## 演示剧本（两个浏览器窗口）

### 场景 A：用户提反馈 → 客服回复 → 用户看见
1. 窗口 1（普通浏览器）：`localStorage` 设 `user:42:user:alice`，刷新页面，右下角气泡开面板 → 反馈 Tab → 提交一条 bug
2. 窗口 2（无痕）：`localStorage` 设 `user:3:support:lily`，访问 `/admin/support/feedback`，看到新工单 → 点进去 → 写 Markdown 回复 → 发送
3. 回窗口 1：刷新后点"我的反馈"看到回复

### 场景 B：用户发消息 → 客服接管 → 对话
1. 窗口 1（Alice）：客服 Tab → 发"我的充值失败了"
2. 窗口 2（Lily）：`/admin/support/chat` → 左侧「等待中」tab 里看到 Alice → 点开 → 点"接管" → 回"你好 Alice，稍等"
3. 窗口 1 立即收到消息，状态显示为 Lily 接入

## Mock 的局限

- **数据纯内存**：重启丢
- **Markdown 渲染偷懒**：只把 `<` 转义了，不走 sanitizer；真后端要接 bluemonday
- **附件上传假装成功**：返回 picsum 占位图，不保存
- **速率限制未实现**：别拿它做压测
- **WS 鉴权只校验 token 格式**：不验签

真实后端请按 `backend-implementation.md` 实现。
