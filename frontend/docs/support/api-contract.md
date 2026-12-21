# 在线反馈 + 客服聊天 · API 契约 v1.0

> 适用范围：`sub2api-auth-v030` 前后端
> 认证：沿用现有 `Authorization: Bearer <token>`（匿名用户允许提交反馈，但不进入"我的反馈"）
> 基础路径：REST `/api/support`；WebSocket `/ws/support`
> 字符串默认 UTF-8；时间统一 ISO-8601 (`2026-12-20T16:05:00Z`)

---

## 一、反馈 REST API

### 1.1 提交反馈
`POST /api/support/feedback`

Request body（JSON）：

| 字段 | 类型 | 必填 | 说明 |
|---|---|---|---|
| type | enum | ✓ | `bug` \| `feature` \| `performance` \| `other` |
| title | string(1-80) | ✓ | 简要标题 |
| content | string(1-2000) | ✓ | 详细描述 |
| attachments | string[] | ✗ | 附件 URL 数组（先调 `/upload` 拿到 URL） |
| contact_email | string | ✗ | 匿名用户必填 |
| meta | object | ✗ | 自动收集的上下文 |
| meta.url | string | ✗ | 当前页面 URL |
| meta.ua | string | ✗ | User-Agent |
| meta.viewport | string | ✗ | `1920x1080` 格式 |
| meta.locale | string | ✗ | `zh` / `en` |
| meta.app_version | string | ✗ | 前端版本号 |

Response `201`:
```json
{
  "id": 1024,
  "status": "pending",
  "created_at": "2026-12-20T16:05:00Z"
}
```

错误：
- `400 VALIDATION_FAILED` — 字段校验不通过
- `429 RATE_LIMITED` — 同一用户 10 分钟内最多 5 条
- `413 PAYLOAD_TOO_LARGE` — 内容超长

---

### 1.2 我的反馈列表
`GET /api/support/feedback/mine?page=1&page_size=20&status=`

Response `200`:
```json
{
  "items": [
    {
      "id": 1024,
      "type": "bug",
      "title": "登录后跳转到空白页",
      "status": "replied",
      "unread_reply": true,
      "created_at": "2026-12-20T16:05:00Z",
      "updated_at": "2026-12-20T18:10:00Z"
    }
  ],
  "total": 5,
  "page": 1,
  "page_size": 20
}
```

`status` 取值：`pending | processing | replied | closed`

---

### 1.3 反馈详情
`GET /api/support/feedback/:id`

Response `200`:
```json
{
  "id": 1024,
  "type": "bug",
  "title": "…",
  "content": "…",
  "attachments": ["https://cdn.usmanta.com/…/shot.png"],
  "status": "replied",
  "meta": { "url": "…", "ua": "…" },
  "replies": [
    {
      "id": 2048,
      "from": "staff",
      "staff_name": "Lily",
      "content": "已修复，感谢反馈",
      "created_at": "2026-12-20T18:10:00Z"
    }
  ],
  "created_at": "…",
  "updated_at": "…"
}
```

---

### 1.4 标记反馈回复已读
`POST /api/support/feedback/:id/read`

Response `200 { "message": "ok" }`

---

### 1.5 附件上传
`POST /api/support/upload`
`Content-Type: multipart/form-data`

| 字段 | 类型 | 说明 |
|---|---|---|
| file | File | 单文件，支持 png/jpg/webp/gif/pdf，≤ 5MB |
| scope | enum | `feedback` 或 `chat` |

Response `201`:
```json
{
  "url": "https://cdn.usmanta.com/support/2026/12/abc123.png",
  "name": "shot.png",
  "size": 102400,
  "mime": "image/png"
}
```

错误：`415 UNSUPPORTED_TYPE`、`413 FILE_TOO_LARGE`

---

### 1.6 客服工作状态
`GET /api/support/agent-status`

Response `200`:
```json
{
  "online": true,
  "online_count": 3,
  "avg_wait_minutes": 2,
  "business_hours": "09:00-22:00",
  "timezone": "Asia/Shanghai"
}
```

无需鉴权，可缓存 30 秒。

---

### 1.7 常见问题 / 快捷回复
`GET /api/support/faq?locale=zh`

Response `200`:
```json
{
  "items": [
    {
      "id": "bind-key",
      "question": "如何绑定 Key？",
      "answer_md": "在 **Keys** 页面点击…",
      "keywords": ["key", "绑定", "bind"]
    }
  ]
}
```

---

## 二、客服聊天 WebSocket

### 2.1 建立连接
`wss://{host}/ws/support?token={JWT}`

- 鉴权：Query string 携带 JWT（因 WS 握手不支持 Authorization header）
- 握手失败：`4401 unauthorized` / `4403 forbidden`
- 心跳：每 30s 客户端发 `{"type":"ping"}`，服务端回 `{"type":"pong"}`；连续 2 次无响应客户端应重连
- 重连：指数退避 1s → 2s → 5s → 10s → 30s（上限）

### 2.2 消息协议

统一帧结构：
```json
{ "type": "...", "payload": { ... }, "msg_id": "uuid-v4", "ts": "2026-12-20T16:05:00Z" }
```

#### ➡️ Client → Server

| type | payload | 说明 |
|---|---|---|
| `ping` | `{}` | 心跳 |
| `hello` | `{ "locale": "zh", "page_url": "..." }` | 连接后首帧，告知上下文 |
| `message.send` | `{ "content": "...", "kind": "text\|image", "attachment_url"?: "..." }` | 发送消息 |
| `message.read` | `{ "upto_msg_id": "..." }` | 已读游标 |
| `typing` | `{ "typing": true }` | 正在输入 |
| `quick_reply.pick` | `{ "faq_id": "bind-key" }` | 点击快捷问题 |
| `transfer.human` | `{}` | 请求转人工 |
| `history.load` | `{ "before_msg_id": "...", "limit": 20 }` | 翻页历史 |

#### ⬅️ Server → Client

| type | payload |
|---|---|
| `pong` | `{}` |
| `welcome` | `{ "session_id": "...", "agent": { "mode": "bot\|human", "name": "...", "avatar": "...", "online": true }, "quick_replies": [...FAQ], "notice"?: "..." }` |
| `message.recv` | `{ "msg_id": "...", "from": "bot\|staff\|system", "staff_name"?: "...", "staff_avatar"?: "...", "kind": "text\|image\|markdown", "content": "...", "attachment_url"?: "..." }` |
| `message.ack` | `{ "client_msg_id": "...", "server_msg_id": "...", "status": "delivered" }` |
| `typing` | `{ "from": "staff", "typing": true }` |
| `agent.switched` | `{ "mode": "human", "staff_name": "Lily" }` |
| `session.closed` | `{ "reason": "idle_timeout\|staff_end" }` |
| `history.chunk` | `{ "items": [ ...message.recv payloads ], "has_more": true }` |
| `error` | `{ "code": "...", "message": "..." }` |

错误码：`RATE_LIMITED`、`CONTENT_TOO_LONG`、`UNAUTHORIZED`、`INTERNAL`

### 2.3 会话规则
- 1 用户同时只有 1 个会话；新连接自动接管旧会话。
- 会话 30 分钟无活动自动关闭（服务端推送 `session.closed`，前端可提示"会话已结束，如需继续请重新发起"）。
- 消息体 `content` 最长 2000 字符；图片走 `/support/upload` 得 URL 后发送 `kind:"image"`。
- 服务端收到 `hello` 之前的任何业务消息一律丢弃并回 `error: HELLO_REQUIRED`。

---

## 三、速率限制

| 动作 | 限制 |
|---|---|
| 提交反馈 | 5 条 / 10 分钟 / 用户 |
| 上传附件 | 20 次 / 小时 / 用户 |
| WS 发消息 | 10 条 / 10 秒 / 用户；超限服务端 `error: RATE_LIMITED` |

---

## 四、管理端（后台工作台）

> 本期前端只实现用户侧；给后端对齐用，可留作下一期。

- `GET /api/admin/support/sessions` 当前会话列表
- `GET /api/admin/support/sessions/:id/messages` 历史
- `POST /api/admin/support/sessions/:id/reply` 坐席回复
- `PATCH /api/admin/support/feedback/:id` 更新反馈状态与批注

---

## 五、安全 & 隐私

- 反馈 `meta` 不收集个人隐私字段（无 cookie、无 localStorage 快照）。
- 附件只接受图片与 PDF；服务端二次校验 MIME + 魔术字节；CDN 回源使用签名 URL，TTL 7 天。
- 全链路 TLS；WS 必须 `wss://`。
- 日志对 `content` 做长度截断，不写明文内容到应用日志。

---

## 六、前后端对齐 checklist

- [ ] 后端返回时间统一 ISO-8601 UTC
- [ ] 错误结构统一 `{ "error": { "code": "...", "message": "..." } }`，HTTP 状态码作为快速分类
- [ ] WS 的 `msg_id` 由客户端生成，用于回执去重
- [ ] CORS 允许前端域；WS Origin 白名单
- [ ] 客服离线时，WS 仍可用（走 bot/留言流程），不要拒绝连接
