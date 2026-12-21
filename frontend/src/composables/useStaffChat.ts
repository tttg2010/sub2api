/**
 * Staff-side WebSocket composable — multi-session awareness.
 * Handles the /ws/support/staff channel defined in api-contract-admin.md § 2.3
 */
import { ref, computed, onBeforeUnmount } from 'vue'
import { useAuthStore } from '@/stores/auth'
import type { StaffChatMessage, StaffSessionSummary } from '@/api/staffSupport'

export type StaffWsStatus = 'idle' | 'connecting' | 'open' | 'closed' | 'error'

export interface StaffWsEvent {
  type: string
  payload: Record<string, any>
}

const HEARTBEAT_MS = 30_000
const BACKOFF_SEQUENCE = [1_000, 2_000, 5_000, 10_000, 30_000]

function uuid(): string {
  if (typeof crypto !== 'undefined' && 'randomUUID' in crypto) {
    return crypto.randomUUID()
  }
  return 'cmid-' + Math.random().toString(36).slice(2) + Date.now().toString(36)
}

function resolveWsUrl(token: string): string {
  const base = import.meta.env.VITE_SUPPORT_STAFF_WS_URL
  if (base) return `${base}?token=${encodeURIComponent(token)}`
  const proto = window.location.protocol === 'https:' ? 'wss:' : 'ws:'
  return `${proto}//${window.location.host}/ws/support/staff?token=${encodeURIComponent(token)}`
}

export interface StaffChatHandlers {
  onSessionWaiting?: (session: StaffSessionSummary) => void
  onSessionClaimed?: (sessionId: string, by: { staff_id: number; name: string }) => void
  onSessionClosed?: (sessionId: string, reason: string) => void
  onMessage?: (msg: StaffChatMessage) => void
  onTyping?: (sessionId: string, typing: boolean) => void
  onStats?: (stats: { waiting: number; mine_active: number }) => void
  onError?: (code: string, message: string) => void
}

export function useStaffChat(handlers: StaffChatHandlers = {}) {
  const authStore = useAuthStore()

  const status = ref<StaffWsStatus>('idle')
  const stats = ref<{ waiting: number; mine_active: number }>({ waiting: 0, mine_active: 0 })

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
    let frame: StaffWsEvent | null = null
    try {
      frame = JSON.parse(raw)
    } catch {
      return
    }
    if (!frame) return
    const p = frame.payload ?? {}
    switch (frame.type) {
      case 'pong':
        return
      case 'welcome':
        if (p.stats) {
          stats.value = p.stats
          handlers.onStats?.(p.stats)
        }
        return
      case 'session.waiting':
        if (p.session) handlers.onSessionWaiting?.(p.session as StaffSessionSummary)
        return
      case 'session.claimed':
        if (p.session_id && p.by) handlers.onSessionClaimed?.(p.session_id, p.by)
        return
      case 'session.closed':
        if (p.session_id) handlers.onSessionClosed?.(p.session_id, p.reason ?? '')
        return
      case 'message.recv':
        handlers.onMessage?.(p as StaffChatMessage)
        return
      case 'typing':
        if (p.session_id != null) handlers.onTyping?.(p.session_id, Boolean(p.typing))
        return
      case 'stats':
        if (p) {
          stats.value = p as any
          handlers.onStats?.(p as any)
        }
        return
      case 'error':
        handlers.onError?.(p.code ?? 'UNKNOWN', p.message ?? '')
        return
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
      socket = new WebSocket(resolveWsUrl(token))
    } catch {
      status.value = 'error'
      scheduleReconnect()
      return
    }
    socket.addEventListener('open', () => {
      status.value = 'open'
      reconnectAttempt = 0
      send('hello', { subscribe: ['waiting', 'assigned_to_me'] })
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

  function sendMessage(session_id: string, content: string, kind: 'text' | 'image' | 'markdown' = 'text', attachment_url?: string) {
    const trimmed = content.trim()
    if (!trimmed && !attachment_url) return false
    return send('message.send', { session_id, content: trimmed, kind, attachment_url })
  }

  function notifyTyping(session_id: string, typing: boolean) {
    send('typing', { session_id, typing })
  }

  function claimOverWs(session_id: string) {
    send('claim', { session_id })
  }

  onBeforeUnmount(() => disconnect())

  return {
    status,
    isConnected,
    stats,
    connect,
    disconnect,
    sendMessage,
    notifyTyping,
    claimOverWs
  }
}
