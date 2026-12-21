# 在线反馈 + 客服 · 集成说明

## 📦 交付清单

- `docs/support/design.html` — 高保真交互稿（浏览器直接打开）
- `docs/support/api-contract.md` — 前后端 API 契约 v1.0
- `src/api/support.ts` — HTTP API 封装
- `src/stores/support.ts` — Pinia store（面板状态 / 未读计数 / 坐席状态）
- `src/composables/useSupportChat.ts` — WebSocket 聊天 composable（含重连+心跳）
- `src/components/support/` — UI 组件
  - `SupportBubble.vue` — 悬浮气泡入口（已挂到 `App.vue`）
  - `SupportPanel.vue` — 面板外壳（Header + Tab）
  - `FeedbackView.vue` / `FeedbackForm.vue` / `FeedbackHistory.vue`
  - `ChatView.vue` / `MessageBubble.vue`
- `src/i18n/locales/{en,zh}/support.ts` — 文案

## 🔧 环境变量

在 `.env.local` 可选配置：

```
# 自建 WebSocket 地址；留空则使用当前 host + wss://host/ws/support
VITE_SUPPORT_WS_URL=wss://api.usmanta.com/ws/support

# 前端版本号（用于反馈 meta.app_version）
VITE_APP_VERSION=1.0.0
```

## 🧩 挂载方式

已在 `src/App.vue` 顶层挂载，自动在所有业务页面显示，且对以下路径隐藏：

- `/login`、`/register`、`/forgot-password`
- 任何在路由 `meta.hideSupport === true` 的页面

组件走 `position: fixed`，不干扰现有布局；z-index = 9998（低于 Toast 的 9999）。

## 🪝 外部调用

打开面板到指定 Tab：

```ts
import { useSupportStore } from '@/stores'
const support = useSupportStore()
support.openPanel('feedback') // 或 'chat'
```

## 🧪 本地联调 Mock

后端未就绪时可在 `vite.config.ts` 加代理或在 `src/api/client.ts` 注入 mock 拦截器。
最小 mock：

- `POST /api/support/feedback` → 返回 `{ id: 1, status: "pending", created_at: new Date().toISOString() }`
- `GET /api/support/feedback/mine` → `{ items: [], total: 0, page:1, page_size:20 }`
- `GET /api/support/agent-status` → `{ online: true, online_count: 1, avg_wait_minutes: 2, business_hours: "09:00-22:00", timezone: "Asia/Shanghai" }`
- WebSocket：先 stub 一个 echo 服务；连接后回 `welcome` 帧带若干 FAQ 即可看到完整 UI。

## ✅ 自检清单

- [ ] `pnpm typecheck` 通过
- [ ] `/login` 页不显示气泡
- [ ] 未登录时客服 Tab 引导登录
- [ ] 反馈提交后自动跳转到"我的反馈"
- [ ] WS 断开后能看到状态条并点击重连
- [ ] 深色主题切换无样式漏
- [ ] 移动端气泡与面板不遮挡关键按钮
