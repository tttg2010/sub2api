/**
 * WebSocket chat composable for the support panel.
 * Handles connect/reconnect/heartbeat and typed message dispatch.
 */
import { ref, computed, onBeforeUnmount } from 'vue'
import { useAuthStore } from '@/stores/auth'
import { buildApiUrl } from '@/api/url'

export type ChatKind = 'text' | 'image' | 'markdown'
export type ChatFrom = 'me' | 'bot' | 'staff' | 'system'

export interface ChatMessage {
  msg_id: string
  client_msg_id?: string
  from: ChatFrom
  staff_name?: string
  staff_avatar?: string
  kind: ChatKind
  content: string
  attachment_url?: string
  ts: string
  status?: 'sending' | 'delivered' | 'failed'
}

export interface QuickReply {
  faq_id: string
  label: string
}

export interface AgentInfo {
  mode: 'bot' | 'human'
  name: string
  avatar?: string
  online: boolean
}

type Status = 'idle' | 'connecting' | 'open' | 'closed' | 'error'

const HEARTBEAT_MS = 30_000
const BACKOFF_SEQUENCE = [1_000, 2_000, 5_000, 10_000, 30_000]

function uuid(): string {
  if (typeof crypto !== 'undefined' && 'randomUUID' in crypto) {
    return crypto.randomUUID()
  }
  return 'cmid-' + Math.random().toString(36).slice(2) + Date.now().toString(36)
}

// 令牌经 Sec-WebSocket-Protocol 传递，不放进 URL。
function openSocket(token: string): WebSocket {
  const url = new URL(buildApiUrl('/support/ws/user'), window.location.origin)
  url.protocol = url.protocol === 'https:' ? 'wss:' : 'ws:'
  return new WebSocket(url.toString(), ['sub2api-support', `jwt.${token}`])
}

export function useSupportChat() {
  const authStore = useAuthStore()

  const status = ref<Status>('idle')
  const messages = ref<ChatMessage[]>([])
  const quickReplies = ref<QuickReply[]>([])
  const agent = ref<AgentInfo | null>(null)
  const typing = ref(false)
  const unread = ref(0)

  let socket: WebSocket | null = null
  let heartbeatTimer: ReturnType<typeof setInterval> | null = null
  let reconnectTimer: ReturnType<typeof setTimeout> | null = null
  let reconnectAttempt = 0
  let manualClosed = false

  const isConnected = computed(() => status.value === 'open')

  function clearTimers() {
    if (heartbeatTimer) {
      clearInterval(heartbeatTimer)
      heartbeatTimer = null
    }
    if (reconnectTimer) {
      clearTimeout(reconnectTimer)
      reconnectTimer = null
    }
  }

  function send(type: string, payload: Record<string, unknown> = {}) {
    if (!socket || socket.readyState !== WebSocket.OPEN) return false
    socket.send(JSON.stringify({ type, payload, msg_id: uuid(), ts: new Date().toISOString() }))
    return true
  }

  function startHeartbeat() {
    clearTimers()
    heartbeatTimer = setInterval(() => send('ping'), HEARTBEAT_MS)
  }

  function scheduleReconnect() {
    if (manualClosed) return
    const delay = BACKOFF_SEQUENCE[Math.min(reconnectAttempt, BACKOFF_SEQUENCE.length - 1)]
    reconnectAttempt += 1
    reconnectTimer = setTimeout(() => connect(), delay)
  }

  function handleFrame(raw: string) {
    let frame: { type: string; payload: Record<string, any> } | null = null
    try {
      frame = JSON.parse(raw)
    } catch {
      return
    }
    if (!frame) return

    switch (frame.type) {
      case 'pong':
        return
      case 'welcome': {
        agent.value = frame.payload.agent as AgentInfo
        const qr = (frame.payload.quick_replies ?? []) as Array<{ id: string; question: string }>
        quickReplies.value = qr.map((it) => ({ faq_id: it.id, label: it.question }))
        if (frame.payload.notice) {
          messages.value.push({
            msg_id: uuid(),
            from: 'system',
            kind: 'text',
            content: String(frame.payload.notice),
            ts: new Date().toISOString()
          })
        }
        break
      }
      case 'message.recv': {
        const p = frame.payload
        messages.value.push({
          msg_id: p.msg_id,
          from: p.from,
          staff_name: p.staff_name,
          staff_avatar: p.staff_avatar,
          kind: p.kind ?? 'text',
          content: p.content,
          attachment_url: p.attachment_url,
          ts: new Date().toISOString(),
          status: 'delivered'
        })
        unread.value += 1
        break
      }
      case 'message.ack': {
        const p = frame.payload
        const msg = messages.value.find((m) => m.client_msg_id === p.client_msg_id)
        if (msg) {
          msg.status = p.status as ChatMessage['status']
          msg.msg_id = p.server_msg_id
        }
        break
      }
      case 'typing':
        typing.value = Boolean(frame.payload.typing)
        break
      case 'agent.switched':
        if (agent.value) {
          agent.value.mode = frame.payload.mode as AgentInfo['mode']
          agent.value.name = frame.payload.staff_name ?? agent.value.name
        }
        messages.value.push({
          msg_id: uuid(),
          from: 'system',
          kind: 'text',
          content: `已为你接入 ${frame.payload.staff_name ?? '客服'}`,
          ts: new Date().toISOString()
        })
        break
      case 'session.closed':
        messages.value.push({
          msg_id: uuid(),
          from: 'system',
          kind: 'text',
          content: '会话已结束，如需继续请重新发送消息。',
          ts: new Date().toISOString()
        })
        break
      case 'history.chunk': {
        const items = (frame.payload.items ?? []) as any[]
        const mapped: ChatMessage[] = items.map((p) => ({
          msg_id: p.msg_id,
          from: p.from === 'user' ? 'me' : p.from,
          staff_name: p.staff_name,
          staff_avatar: p.staff_avatar,
          kind: p.kind ?? 'text',
          content: p.content,
          attachment_url: p.attachment_url,
          ts: p.ts ?? new Date().toISOString(),
          status: 'delivered'
        }))
        // 服务端在每次连接后下发完整历史，直接替换避免重连重复
        messages.value = mapped
        break
      }
      case 'error':
        messages.value.push({
          msg_id: uuid(),
          from: 'system',
          kind: 'text',
          content: `⚠️ ${frame.payload.message ?? '发生错误'}`,
          ts: new Date().toISOString()
        })
        break
    }
  }

  function connect() {
    if (socket && (socket.readyState === WebSocket.OPEN || socket.readyState === WebSocket.CONNECTING)) {
      return
    }
    const token = authStore.token
    if (!token) {
      status.value = 'error'
      return
    }
    manualClosed = false
    status.value = 'connecting'
    try {
      socket = openSocket(token)
    } catch (e) {
      status.value = 'error'
      scheduleReconnect()
      return
    }

    socket.addEventListener('open', () => {
      status.value = 'open'
      reconnectAttempt = 0
      send('hello', {
        locale: document.documentElement.getAttribute('lang') ?? 'en',
        page_url: window.location.href
      })
      startHeartbeat()
    })
    socket.addEventListener('message', (ev) => handleFrame(ev.data))
    socket.addEventListener('close', () => {
      status.value = 'closed'
      clearTimers()
      scheduleReconnect()
    })
    socket.addEventListener('error', () => {
      status.value = 'error'
    })
  }

  function disconnect() {
    manualClosed = true
    clearTimers()
    if (socket) {
      socket.close()
      socket = null
    }
    status.value = 'idle'
  }

  function sendText(content: string, attachment_url?: string, kind: ChatKind = 'text') {
    const trimmed = content.trim()
    if (!trimmed && !attachment_url) return
    const client_msg_id = uuid()
    const local: ChatMessage = {
      msg_id: client_msg_id,
      client_msg_id,
      from: 'me',
      kind,
      content: trimmed,
      attachment_url,
      ts: new Date().toISOString(),
      status: 'sending'
    }
    messages.value.push(local)
    const ok = send('message.send', { content: trimmed, kind, attachment_url, client_msg_id })
    if (!ok) local.status = 'failed'
  }

  function pickQuickReply(faq_id: string) {
    send('quick_reply.pick', { faq_id })
  }

  function requestHuman() {
    send('transfer.human')
  }

  function markRead() {
    const last = messages.value[messages.value.length - 1]
    if (last && last.msg_id) send('message.read', { upto_msg_id: last.msg_id })
    unread.value = 0
  }

  function notifyTyping(isTyping: boolean) {
    send('typing', { typing: isTyping })
  }

  onBeforeUnmount(() => disconnect())

  return {
    status,
    isConnected,
    messages,
    quickReplies,
    agent,
    typing,
    unread,
    connect,
    disconnect,
    sendText,
    pickQuickReply,
    requestHuman,
    markRead,
    notifyTyping
  }
}
