# 在线反馈与客服

- 前端：`src/components/support/`、`src/views/admin/Support*.vue`
- 后端：`internal/handler/support*.go`、`internal/service/support.go`、迁移 `256_support_system.sql`
- 用户接口 `/api/v1/support/*`，坐席接口 `/api/v1/support-desk/*`（admin 或 support 角色）
- WebSocket `/api/v1/support/ws/{user,staff}`，令牌放在子协议 `jwt.<token>`
- 实时消息在单进程内分发；多实例部署前需改为 Redis 发布订阅
