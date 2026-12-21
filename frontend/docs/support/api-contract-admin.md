# 客服工作台 · 管理端 API 契约 v1.0（补丁）

> 补充 `api-contract.md` 第四节。所有端点要求 `role ∈ {admin, support}`；失败返回 `403 FORBIDDEN`。
> 基础路径：REST `/api/admin/support`；坐席 WebSocket `/ws/support/staff`

---

## 一、反馈工单（第一步）

### 1.1 列表
`GET /api/admin/support/feedback`

Query：

| 参数 | 类型 | 说明 |
|---|---|---|
| status | `pending \| processing \| replied \| closed` | 可选 |
| type | `bug \| feature \| performance \| other` | 可选 |
| q | string | 标题/内容模糊匹配，可选 |
| assignee_id | number | 分配给谁，可选；`me` 表示当前坐席 |
| unread_only | 0 \| 1 | 只看有未处理回复的 |
| page | number | 默认 1 |
| page_size | number | 默认 20，≤ 100 |

Response `200`:
```json
{
  "items": [
    {
      "id": 1024,
      "type": "bug",
      "title": "登录后跳转到空白页",
      "status": "pending",
      "user_id": 42,
      "user_email": "a@b.com",
      "user_display": "zhang",
      "assignee_id": null,
      "assignee_name": null,
      "has_new_user_reply": true,
      "created_at": "2026-12-20T16:05:00Z",
      "updated_at": "2026-12-20T18:10:00Z"
    }
  ],
  "total": 128,
  "page": 1,
  "page_size": 20,
  "counts_by_status": { "pending": 20, "processing": 7, "replied": 95, "closed": 6 }
}
```

### 1.2 详情
`GET /api/admin/support/feedback/:id`

Response `200`:
```json
{
  "id": 1024,
  "type": "bug",
  "title": "…",
  "content": "…",
  "attachments": ["https://…/shot.png"],
  "status": "pending",
  "assignee_id": null,
  "assignee_name": null,
  "internal_notes": "",
  "user": { "id": 42, "email": "a@b.com", "display": "zhang" },
  "meta": {
    "url": "https://usmanta.com/dashboard",
    "ua": "Mozilla/5.0 …",
    "viewport": "1920x1080",
    "locale": "zh",
    "app_version": "1.0.0"
  },
  "replies": [
    {
      "id": 2048,
      "from": "staff",
      "staff_id": 3,
      "staff_name": "Lily",
      "content_md": "已复现，正在修复",
      "content_html": "<p>已复现，正在修复</p>",
      "created_at": "2026-12-20T18:10:00Z"
    },
    {
      "id": 2049,
      "from": "user",
      "content_md": "辛苦了，谢谢",
      "created_at": "2026-12-20T18:20:00Z"
    }
  ],
  "created_at": "…",
  "updated_at": "…"
}
```

### 1.3 回复（Markdown）
`POST /api/admin/support/feedback/:id/reply`

Body:
```json
{
  "content_md": "**已修复**，请刷新重试。",
  "transition_to": "replied"   // 可选：发送后顺带把状态改为 replied
}
```

- 服务端渲染 Markdown 后统一存 `content_md` 原文 + 渲染后的 `content_html`（白名单过滤，禁 `<script>` 等）
- 自动写入 `author = 当前坐席`
- 自动触发用户侧消息通知（反馈列表 unread_reply = true）

Response `201`:
```json
{
  "id": 2050,
  "status": "replied",
  "reply": { "id": 2050, "from": "staff", "staff_name": "Lily", "content_md": "…", "content_html": "…", "created_at": "…" }
}
```

### 1.4 修改工单
`PATCH /api/admin/support/feedback/:id`

Body（任意组合）：
```json
{
  "status": "processing",
  "assignee_id": 3,
  "internal_notes": "等后端 fix #228",
  "priority": "high"
}
```

Response `200`：同 1.2 的详情结构。

- 允许的 status 流转：`pending → processing → replied → closed`；可从 `closed` 回到 `pending` （reopen）
- `internal_notes` 不对用户展示

### 1.5 批量操作
`POST /api/admin/support/feedback/bulk`

```json
{ "ids": [1024, 1025], "action": "close" | "assign", "assignee_id": 3 }
```

Response `200 { "updated": 2 }`

---

## 二、在线会话（第二步前置契约，仅先声明）

> 第一步只实现工单；下面接口留作下回合实现，前端预先写死类型以便后端对齐。

### 2.1 会话列表
`GET /api/admin/support/sessions?state=waiting|active|all`

```json
{
  "items": [
    {
      "session_id": "ss_01HV…",
      "user_id": 42,
      "user_email": "a@b.com",
      "state": "waiting",
      "assignee_id": null,
      "last_message_preview": "我充了 20 刀，账户没到账",
      "last_message_at": "2026-12-20T16:33:00Z",
      "wait_seconds": 65,
      "unread_staff": 2
    }
  ]
}
```

### 2.2 接管 / 转接 / 结束
- `POST /api/admin/support/sessions/:id/claim`
- `POST /api/admin/support/sessions/:id/transfer`  body: `{ "to_staff_id": 7 }`
- `POST /api/admin/support/sessions/:id/close`     body: `{ "reason": "resolved" }`

### 2.3 坐席 WebSocket
`wss://{host}/ws/support/staff?token={JWT}`

#### Client → Server
| type | payload |
|---|---|
| `hello` | `{ "subscribe": ["waiting", "assigned_to_me"] }` |
| `message.send` | `{ "session_id": "...", "content": "...", "kind": "text\|image\|markdown", "attachment_url"?: "..." }` |
| `typing` | `{ "session_id": "...", "typing": true }` |
| `claim` | `{ "session_id": "..." }` |

#### Server → Client
| type | payload |
|---|---|
| `welcome` | `{ "staff_id": 3, "stats": { "waiting": 2, "mine_active": 1 } }` |
| `session.waiting` | `{ "session": SessionSummary }` 新会话等待中 |
| `session.claimed` | `{ "session_id": "...", "by": { "staff_id": 3, "name": "Lily" } }` |
| `message.recv` | `{ "session_id": "...", "msg_id": "...", "from": "user\|staff\|system", "kind": "text\|image\|markdown", "content": "...", "staff_name"?: "...", "attachment_url"?: "..." }` |
| `typing` | `{ "session_id": "...", "from": "user", "typing": true }` |
| `session.closed` | `{ "session_id": "...", "reason": "resolved\|idle_timeout\|user_left" }` |

---

## 三、权限与审计

- 所有 `/api/admin/support/*` 请求：后端校验 `role ∈ {admin, support}`；越权 `403`
- 工单回复、状态变更、分配变更全部写入 `audit_logs` 表，字段：`actor_id`, `target_type='feedback'`, `target_id`, `action`, `before`, `after`, `created_at`
- support 角色不可访问其他 `/admin/*` 后台（如用户管理、财务、设置），仅支持 `/admin/support/*` 子树
- admin 角色可访问所有后台 + support 子树

---

## 四、速率限制

| 动作 | 限制 |
|---|---|
| 工单回复 | 30 条 / 分钟 / 坐席 |
| 状态变更 | 60 次 / 分钟 / 坐席 |
| 坐席 WS 发消息 | 60 条 / 10 秒 / 坐席 |
