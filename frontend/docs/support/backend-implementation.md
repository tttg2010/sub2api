# 后端实现清单 · 客服系统（用户侧 + 坐席端）

> 面向 `sub2api-auth-v030/backend`（Go + Gin + ent ORM）
> 前端代码：commit `7ae1f9a8a`
> 本文件就是给后端同学的一张"做完就能联调"的作业单。

---

## 一、整体工作量

| 块 | 文件 | 代码量估 |
|---|---|---|
| ent schema + migration | 4 张新表 + users 枚举扩展 | ~250 行 |
| 用户侧 REST（7 个） | `handler/support_handler.go` + `service/support_service.go` | ~600 行 |
| 管理端工单 REST（5 个） | `handler/admin/support_feedback_handler.go` | ~400 行 |
| 管理端会话 REST（5 个） | `handler/admin/support_session_handler.go` | ~400 行 |
| 用户 WebSocket | `handler/support_ws.go` | ~400 行 |
| 坐席 WebSocket | `handler/admin/support_staff_ws.go` | ~400 行 |
| 消息路由（Hub） | `service/support_hub.go` | ~300 行 |
| 鉴权中间件扩展 | middleware 新增 `RequireSupportStaff` | ~40 行 |
| 单元测试 | 覆盖关键流转 | ~600 行 |
| **合计** | — | **~3400 行** |

**粗估一人耗时**：**3–5 天**（熟悉本项目 Go 栈）。

---

## 二、数据库迁移

### 2.1 扩展 `users.role` 枚举

```sql
-- 老枚举：'admin' | 'user'
-- 新枚举：'admin' | 'user' | 'support'
-- MySQL:
ALTER TABLE users MODIFY COLUMN role ENUM('admin','user','support') NOT NULL DEFAULT 'user';
-- PostgreSQL:
ALTER TYPE user_role ADD VALUE 'support';
```

ent schema（`ent/schema/user.go`）：
```go
field.Enum("role").
    Values("admin", "user", "support").
    Default("user")
```

### 2.2 四张新表

```sql
-- 反馈工单
CREATE TABLE support_feedback (
  id BIGINT PRIMARY KEY AUTO_INCREMENT,
  user_id BIGINT NULL,                                 -- 匿名反馈时为 NULL
  contact_email VARCHAR(255) NULL,                     -- 匿名反馈必填
  type ENUM('bug','feature','performance','other') NOT NULL,
  title VARCHAR(160) NOT NULL,
  content TEXT NOT NULL,
  attachments JSON NOT NULL,                           -- ["url", ...]
  meta JSON NOT NULL,                                  -- { url, ua, viewport, locale, app_version }
  status ENUM('pending','processing','replied','closed') NOT NULL DEFAULT 'pending',
  priority ENUM('low','normal','high','urgent') NOT NULL DEFAULT 'normal',
  assignee_id BIGINT NULL,
  internal_notes TEXT NULL,
  has_new_user_reply TINYINT(1) NOT NULL DEFAULT 0,    -- 坐席端红点
  has_new_staff_reply TINYINT(1) NOT NULL DEFAULT 0,   -- 用户侧红点
  created_at DATETIME NOT NULL,
  updated_at DATETIME NOT NULL,
  INDEX idx_user (user_id),
  INDEX idx_assignee (assignee_id),
  INDEX idx_status (status),
  INDEX idx_updated (updated_at DESC)
);

-- 工单回复
CREATE TABLE support_feedback_reply (
  id BIGINT PRIMARY KEY AUTO_INCREMENT,
  feedback_id BIGINT NOT NULL,
  from_role ENUM('staff','user','system') NOT NULL,
  staff_id BIGINT NULL,                                -- from=staff 时填
  content_md TEXT NOT NULL,
  content_html TEXT NOT NULL,                          -- 服务端渲染并清洗后缓存
  created_at DATETIME NOT NULL,
  INDEX idx_feedback (feedback_id, created_at),
  FOREIGN KEY (feedback_id) REFERENCES support_feedback(id) ON DELETE CASCADE
);

-- 在线会话
CREATE TABLE support_session (
  id VARCHAR(40) PRIMARY KEY,                          -- ss_<ulid>
  user_id BIGINT NOT NULL,
  state ENUM('waiting','active','closed') NOT NULL DEFAULT 'waiting',
  assignee_id BIGINT NULL,
  started_at DATETIME NOT NULL,
  ended_at DATETIME NULL,
  close_reason VARCHAR(64) NULL,
  last_message_at DATETIME NULL,
  last_message_preview VARCHAR(200) NULL,
  unread_staff INT NOT NULL DEFAULT 0,
  INDEX idx_user (user_id),
  INDEX idx_state (state),
  INDEX idx_assignee (assignee_id),
  INDEX idx_last (last_message_at DESC)
);

-- 聊天消息
CREATE TABLE support_message (
  id VARCHAR(40) PRIMARY KEY,                          -- msg_<ulid>
  session_id VARCHAR(40) NOT NULL,
  from_role ENUM('user','staff','bot','system') NOT NULL,
  staff_id BIGINT NULL,
  kind ENUM('text','image','markdown') NOT NULL DEFAULT 'text',
  content TEXT NOT NULL,
  attachment_url VARCHAR(500) NULL,
  created_at DATETIME NOT NULL,
  INDEX idx_session (session_id, created_at),
  FOREIGN KEY (session_id) REFERENCES support_session(id) ON DELETE CASCADE
);
```

---

## 三、路由挂载（`server/router.go` 或等价位置）

```go
// 用户侧（仅需 auth 中间件）
support := api.Group("/support").Use(middleware.RequireAuth())
{
    support.POST("/feedback",              h.Support.CreateFeedback)
    support.GET("/feedback/mine",          h.Support.ListMyFeedback)
    support.GET("/feedback/:id",           h.Support.GetMyFeedback)
    support.POST("/feedback/:id/read",     h.Support.MarkFeedbackRead)
    support.POST("/upload",                h.Support.Upload)
    support.GET("/agent-status",           h.Support.GetAgentStatus)  // 可匿名，也放这里偷懒
    support.GET("/faq",                    h.Support.GetFAQ)          // 同上
}

// 管理端（admin 或 support 角色）
adminSupport := api.Group("/admin/support").Use(middleware.RequireSupportStaff())
{
    adminSupport.GET("/feedback",             h.AdminSupport.ListFeedback)
    adminSupport.GET("/feedback/:id",         h.AdminSupport.GetFeedback)
    adminSupport.POST("/feedback/:id/reply",  h.AdminSupport.Reply)
    adminSupport.PATCH("/feedback/:id",       h.AdminSupport.PatchFeedback)
    adminSupport.POST("/feedback/bulk",       h.AdminSupport.BulkFeedback)

    adminSupport.GET("/sessions",                   h.AdminSupport.ListSessions)
    adminSupport.GET("/sessions/:id",               h.AdminSupport.GetSession)
    adminSupport.POST("/sessions/:id/claim",        h.AdminSupport.ClaimSession)
    adminSupport.POST("/sessions/:id/transfer",     h.AdminSupport.TransferSession)
    adminSupport.POST("/sessions/:id/close",        h.AdminSupport.CloseSession)
    adminSupport.GET("/staff",                      h.AdminSupport.ListStaff)
}

// WebSocket（鉴权在 handler 里从 query token 解）
r.GET("/ws/support",       h.Support.UserWebSocket)
r.GET("/ws/support/staff", h.AdminSupport.StaffWebSocket)
```

---

## 四、角色中间件（新增）

```go
// internal/middleware/support_staff.go
package middleware

import (
    "net/http"
    "github.com/gin-gonic/gin"
)

func RequireSupportStaff() gin.HandlerFunc {
    return func(c *gin.Context) {
        role, _ := c.Get("user_role")   // 由现有 RequireAuth 注入
        if role == "admin" || role == "support" {
            c.Next()
            return
        }
        c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
            "error": gin.H{"code": "FORBIDDEN", "message": "support staff only"},
        })
    }
}
```

---

## 五、消息路由 Hub（核心抽象）

两个 WS 要能互相推送，用进程内 Hub 起步，后面加 Redis pub/sub 时只换 backend：

```go
// internal/service/support_hub.go
package service

import "sync"

type Hub struct {
    mu             sync.RWMutex
    userConns      map[int64]*UserConn           // userID → 唯一连接
    staffConns     map[int64]*StaffConn          // staffID → 唯一连接
    sessionOfUser  map[int64]string              // userID → sessionID
}

type Frame struct {
    Type    string      `json:"type"`
    Payload interface{} `json:"payload"`
    MsgID   string      `json:"msg_id"`
    Ts      string      `json:"ts"`
}

// 用户发消息 → 落库 → 通知所有订阅该会话/等待池的坐席
func (h *Hub) PublishUserMessage(sessionID string, msg SupportMessage) { /* ... */ }
// 坐席发消息 → 落库 → 通知对应用户
func (h *Hub) PublishStaffMessage(sessionID string, msg SupportMessage) { /* ... */ }
// 新会话等待 → 通知所有坐席
func (h *Hub) PublishSessionWaiting(summary SessionSummary) { /* ... */ }
// 接管 → 通知其他坐席（锁定该会话归属）
func (h *Hub) PublishSessionClaimed(sessionID string, by StaffRef) { /* ... */ }
```

Hub 以单例注入到两个 WS handler。

---

## 六、WebSocket Handler 骨架（关键细节）

### 6.1 用户侧（`support_ws.go`）

```go
func (h *SupportHandler) UserWebSocket(c *gin.Context) {
    // 1. 从 query 的 token 解用户
    token := c.Query("token")
    userID, err := h.auth.ParseJWT(token)
    if err != nil {
        c.AbortWithStatus(http.StatusUnauthorized); return
    }
    conn, err := wsUpgrader.Upgrade(c.Writer, c.Request, nil)
    if err != nil { return }
    defer conn.Close()

    uc := &UserConn{userID: userID, conn: conn, send: make(chan Frame, 64)}
    h.hub.RegisterUser(uc); defer h.hub.UnregisterUser(uc)

    // 2. 写泵 + 读泵（标准 gorilla 模式）
    go uc.writePump()

    // 3. 等 hello 帧；之后进入读循环处理 message.send / typing / quick_reply.pick / transfer.human / message.read / history.load / ping
    //    所有业务消息都先经 hub.PublishXxx 落库 + 通知
}
```

### 6.2 坐席侧（`support_staff_ws.go`）

与用户侧对偶，区别：
- `hello` 时 subscribe `waiting` 或 `assigned_to_me`
- 发消息必须带 `session_id`
- 支持 `claim` 帧（会同步落库 + 通过 Hub 通知其他坐席和对应用户）

---

## 七、Markdown 渲染 + 清洗

工单回复：
```go
import (
    "github.com/yuin/goldmark"
    "github.com/microcosm-cc/bluemonday"
)

func renderMarkdown(md string) string {
    var buf bytes.Buffer
    _ = goldmark.Convert([]byte(md), &buf)
    policy := bluemonday.UGCPolicy()
    policy.AllowAttrs("class").Globally()
    return policy.Sanitize(buf.String())
}
```

依赖：
```
go get github.com/yuin/goldmark
go get github.com/microcosm-cc/bluemonday
```

---

## 八、速率限制对齐

复用 `internal/middleware/rate_limiter.go`：
- 提交反馈：5/10min/user
- 上传附件：20/hour/user
- 用户 WS 发消息：10/10s/user
- 工单回复：30/min/staff
- 坐席 WS 发消息：60/10s/staff

---

## 九、审计日志

所有状态变更、回复、接管、转接、关闭写入 `audit_logs`：
```go
auditLog.Write(ctx, audit.Entry{
    ActorID:    staffID,
    TargetType: "feedback",
    TargetID:   feedback.ID,
    Action:     "reply",
    Before:     oldJSON,
    After:      newJSON,
})
```

---

## 十、联调自检清单（做完后对照）

**用户侧**
- [ ] 登录用户 POST `/api/support/feedback` 成功落库
- [ ] 匿名访客需传 `contact_email`，否则 400
- [ ] `/api/support/feedback/mine` 分页正确、只返回当前用户
- [ ] WS 连接后立即收到 `welcome` + FAQ 快捷问题
- [ ] 用户发 `message.send` 后，所有订阅等待池的坐席收到 `session.waiting`
- [ ] 坐席发消息后用户 WS 收到 `message.recv`，发送方收到 `message.ack`

**坐席端**
- [ ] `role=user` 的 JWT 握手 WS/REST 都返回 403
- [ ] `role=support` 可访问 `/api/admin/support/*`，但不可访问其他 `/api/admin/*`
- [ ] `role=admin` 可访问所有 `/api/admin/*`
- [ ] 工单回复后 `content_html` 已渲染 Markdown 且 `<script>` 被清洗
- [ ] `/sessions/:id/claim` 并发只有一个坐席成功（唯一 index 或乐观锁）
- [ ] `/sessions/:id/transfer` 之后原坐席 WS 收到会话移除事件

**边界**
- [ ] WS 心跳丢两次服务端主动断开
- [ ] 同一用户二次 WS 握手，老连接被踢
- [ ] 速率限制触发返回 `error: RATE_LIMITED`

---

## 十一、推荐实施顺序

1. **D1**: migration + ent schema + 用户侧 7 个 REST
2. **D2**: 管理端工单 5 个 REST + Markdown 渲染 + 鉴权中间件
3. **D3**: 用户侧 WS + Hub
4. **D4**: 坐席 WS + 会话 5 个 REST
5. **D5**: 速率限制 + 审计 + 测试 + 联调

和前端的联调可以从 D1 结束就开始（反馈侧立即可用），WS 部分在 D3 之后开始。

---

## 十二、给前端的反向提醒

后端完成后，前端需要确认：
- `apiClient` 的 baseURL 已经指向后端
- `vite` dev 代理把 `/api/*` 和 `/ws/*` 转到后端端口
- 如用独立域名，WS 的 `VITE_SUPPORT_WS_URL` 和 `VITE_SUPPORT_STAFF_WS_URL` 需显式配置

对齐完成后，`pnpm build && 部署 dist/` 即可上线。
