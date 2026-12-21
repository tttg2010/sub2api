#!/usr/bin/env node
/**
 * Mock Support Backend for usmanta frontend.
 *
 * Boots at http://127.0.0.1:4005 and provides:
 *   REST  /api/support/*             (user side)
 *   REST  /api/admin/support/*       (staff side)
 *   WS    /ws/support?token=...      (user chat)
 *   WS    /ws/support/staff?token=...(staff chat)
 *
 * The "token" is a plain string of the form `user:<id>:<role>:<display>`
 * so you can switch personas without a real JWT:
 *   user:42:user:alice
 *   user:3:support:lily
 *   user:1:admin:zac
 *
 * Usage (from frontend dir):
 *   node docs/support/mock-server.mjs
 *   # then start frontend with:
 *   VITE_SUPPORT_WS_URL=ws://127.0.0.1:4005/ws/support \
 *   VITE_SUPPORT_STAFF_WS_URL=ws://127.0.0.1:4005/ws/support/staff \
 *   npm run dev -- --host
 *   # and in vite.config.ts proxy /api → http://127.0.0.1:4005
 *
 * Requires: node >= 18, `npm i -g ws` (or run `node --experimental-permissions ...`).
 */

import http from 'node:http'
import { WebSocketServer } from 'ws'
import { randomUUID } from 'node:crypto'

const PORT = Number(process.env.MOCK_SUPPORT_PORT || 4005)

// ---------- In-memory store ----------
const db = {
  feedbacks: /** @type {Array<any>} */ ([]),
  feedbackReplies: /** @type {Record<number, any[]>} */ ({}),
  sessions: /** @type {Record<string, any>} */ ({}),
  messages: /** @type {Record<string, any[]>} */ ({}),
  staff: [
    { id: 3, email: 'lily@usmanta.local', username: 'lily', display: 'Lily' },
    { id: 4, email: 'kent@usmanta.local', username: 'kent', display: 'Kent' }
  ],
  faq: [
    { id: 'bind-key', question: '如何绑定 Key？', answer_md: '在 **Keys** 页面点击绑定。', keywords: ['key', '绑定'] },
    { id: 'billing', question: '计费说明', answer_md: '按模型分级计费，详见文档。', keywords: ['bill', '计费'] },
    { id: 'recharge', question: '充值失败', answer_md: '请检查支付渠道状态或联系客服。', keywords: ['recharge', '充值'] }
  ],
  nextFeedbackId: 1000,
  nextReplyId: 5000
}

/** @type {Map<number, Set<import('ws').WebSocket>>} */
const userConns = new Map()
/** @type {Map<number, Set<import('ws').WebSocket>>} */
const staffConns = new Map()

// ---------- Helpers ----------
function parseToken(raw) {
  if (!raw) return null
  const [tag, idStr, role, display] = raw.split(':')
  if (tag !== 'user' || !idStr || !role) return null
  return { id: Number(idStr), role, display: display || role }
}

function jsonBody(req) {
  return new Promise((resolve) => {
    let buf = ''
    req.on('data', (c) => (buf += c))
    req.on('end', () => {
      try { resolve(buf ? JSON.parse(buf) : {}) } catch { resolve({}) }
    })
  })
}

function sendJSON(res, code, body) {
  res.writeHead(code, { 'Content-Type': 'application/json', 'Access-Control-Allow-Origin': '*' })
  res.end(JSON.stringify(body))
}

function nowIso() { return new Date().toISOString() }

function sendFrame(ws, type, payload) {
  if (ws.readyState !== 1) return
  ws.send(JSON.stringify({ type, payload, msg_id: randomUUID(), ts: nowIso() }))
}

function broadcastStaff(type, payload) {
  for (const set of staffConns.values()) for (const ws of set) sendFrame(ws, type, payload)
}

function broadcastUser(userId, type, payload) {
  const set = userConns.get(userId)
  if (!set) return
  for (const ws of set) sendFrame(ws, type, payload)
}

function auth(req, requireRoles) {
  const token = (req.headers['authorization'] || '').replace(/^Bearer\s+/i, '') ||
                new URL(req.url, 'http://x').searchParams.get('token') || ''
  const u = parseToken(token)
  if (!u) return null
  if (requireRoles && !requireRoles.includes(u.role)) return 'FORBIDDEN'
  return u
}

function feedbackSummary(f) {
  return {
    id: f.id,
    type: f.type,
    title: f.title,
    status: f.status,
    user_id: f.user_id,
    user_email: f.user_email,
    user_display: f.user_display,
    assignee_id: f.assignee_id,
    assignee_name: f.assignee_name,
    has_new_user_reply: f.has_new_user_reply,
    priority: f.priority,
    created_at: f.created_at,
    updated_at: f.updated_at,
    unread_reply: f.has_new_staff_reply
  }
}

function countsByStatus() {
  const c = { pending: 0, processing: 0, replied: 0, closed: 0 }
  for (const f of db.feedbacks) c[f.status] = (c[f.status] || 0) + 1
  return c
}

function getOrCreateSession(userId, display) {
  const existing = Object.values(db.sessions).find((s) => s.user_id === userId && s.state !== 'closed')
  if (existing) return existing
  const id = 'ss_' + randomUUID().replace(/-/g, '').slice(0, 20)
  const session = {
    session_id: id,
    user_id: userId,
    user_email: display + '@mock.local',
    user_display: display,
    state: 'waiting',
    assignee_id: null,
    assignee_name: null,
    started_at: nowIso(),
    last_message_at: nowIso(),
    last_message_preview: '',
    unread_staff: 0,
    wait_seconds: 0
  }
  db.sessions[id] = session
  db.messages[id] = []
  return session
}

function appendMessage(sessionId, msg) {
  db.messages[sessionId] = db.messages[sessionId] || []
  db.messages[sessionId].push(msg)
  const s = db.sessions[sessionId]
  if (s) {
    s.last_message_at = msg.ts
    s.last_message_preview = msg.content.slice(0, 80)
    if (msg.from === 'user') s.unread_staff += 1
  }
}

// ---------- HTTP router ----------
const server = http.createServer(async (req, res) => {
  // CORS preflight
  if (req.method === 'OPTIONS') {
    res.writeHead(204, {
      'Access-Control-Allow-Origin': '*',
      'Access-Control-Allow-Methods': 'GET,POST,PATCH,DELETE,OPTIONS',
      'Access-Control-Allow-Headers': 'Authorization, Content-Type'
    })
    return res.end()
  }

  const url = new URL(req.url, 'http://x')
  const path = url.pathname
  const method = req.method

  // --- Public user-side ---
  if (path === '/api/support/agent-status' && method === 'GET') {
    return sendJSON(res, 200, { online: true, online_count: 2, avg_wait_minutes: 2, business_hours: '09:00-22:00', timezone: 'Asia/Shanghai' })
  }
  if (path === '/api/support/faq' && method === 'GET') {
    return sendJSON(res, 200, { items: db.faq })
  }
  if (path === '/api/support/upload' && method === 'POST') {
    // Pretend we uploaded something; the real impl would parse multipart.
    return sendJSON(res, 201, { url: 'https://picsum.photos/seed/' + Date.now() + '/400/300', name: 'shot.png', size: 102400, mime: 'image/png' })
  }
  if (path === '/api/support/feedback' && method === 'POST') {
    const body = await jsonBody(req)
    const u = auth(req, null)
    const id = ++db.nextFeedbackId
    const f = {
      id,
      type: body.type || 'other',
      title: body.title || '(no title)',
      content: body.content || '',
      attachments: body.attachments || [],
      meta: body.meta || {},
      status: 'pending',
      priority: 'normal',
      user_id: u?.id ?? null,
      user_email: u ? (u.display + '@mock.local') : (body.contact_email || 'anon@mock.local'),
      user_display: u?.display ?? (body.contact_email || 'Anonymous'),
      assignee_id: null,
      assignee_name: null,
      internal_notes: '',
      has_new_user_reply: true,
      has_new_staff_reply: false,
      created_at: nowIso(),
      updated_at: nowIso()
    }
    db.feedbacks.unshift(f)
    db.feedbackReplies[id] = []
    broadcastStaff('stats', { waiting: Object.values(db.sessions).filter(s => s.state === 'waiting').length, mine_active: 0 })
    return sendJSON(res, 201, { id, status: f.status, created_at: f.created_at })
  }
  if (path === '/api/support/feedback/mine' && method === 'GET') {
    const u = auth(req, null)
    if (!u) return sendJSON(res, 401, { error: { code: 'UNAUTHORIZED', message: 'login required' } })
    const mine = db.feedbacks.filter((f) => f.user_id === u.id)
    return sendJSON(res, 200, {
      items: mine.map(feedbackSummary),
      total: mine.length, page: 1, page_size: 20
    })
  }
  const feedbackIdMatch = path.match(/^\/api\/support\/feedback\/(\d+)$/)
  if (feedbackIdMatch && method === 'GET') {
    const id = Number(feedbackIdMatch[1])
    const f = db.feedbacks.find((x) => x.id === id)
    if (!f) return sendJSON(res, 404, { error: { code: 'NOT_FOUND', message: 'not found' } })
    return sendJSON(res, 200, { ...feedbackSummary(f), content: f.content, attachments: f.attachments, meta: f.meta, replies: db.feedbackReplies[id] || [] })
  }
  const feedbackReadMatch = path.match(/^\/api\/support\/feedback\/(\d+)\/read$/)
  if (feedbackReadMatch && method === 'POST') {
    const id = Number(feedbackReadMatch[1])
    const f = db.feedbacks.find((x) => x.id === id)
    if (f) f.has_new_staff_reply = false
    return sendJSON(res, 200, { message: 'ok' })
  }

  // --- Admin: feedback ---
  if (path === '/api/admin/support/feedback' && method === 'GET') {
    const u = auth(req, ['admin', 'support'])
    if (u === 'FORBIDDEN' || !u) return sendJSON(res, 403, { error: { code: 'FORBIDDEN', message: 'staff only' } })
    const status = url.searchParams.get('status')
    const typeQ = url.searchParams.get('type')
    const q = (url.searchParams.get('q') || '').toLowerCase()
    const assignee = url.searchParams.get('assignee_id')
    let items = db.feedbacks.slice()
    if (status) items = items.filter((x) => x.status === status)
    if (typeQ) items = items.filter((x) => x.type === typeQ)
    if (q) items = items.filter((x) => (x.title + x.content).toLowerCase().includes(q))
    if (assignee === 'me') items = items.filter((x) => x.assignee_id === u.id)
    const page = Number(url.searchParams.get('page') || 1)
    const size = Number(url.searchParams.get('page_size') || 20)
    const total = items.length
    items = items.slice((page - 1) * size, page * size).map(feedbackSummary)
    return sendJSON(res, 200, { items, total, page, page_size: size, counts_by_status: countsByStatus() })
  }
  const adminFbMatch = path.match(/^\/api\/admin\/support\/feedback\/(\d+)(\/reply)?$/)
  if (adminFbMatch) {
    const u = auth(req, ['admin', 'support'])
    if (!u || u === 'FORBIDDEN') return sendJSON(res, 403, { error: { code: 'FORBIDDEN', message: 'staff only' } })
    const id = Number(adminFbMatch[1])
    const f = db.feedbacks.find((x) => x.id === id)
    if (!f) return sendJSON(res, 404, { error: { code: 'NOT_FOUND', message: 'not found' } })
    if (method === 'GET' && !adminFbMatch[2]) {
      return sendJSON(res, 200, {
        ...f,
        user: { id: f.user_id, email: f.user_email, display: f.user_display },
        replies: db.feedbackReplies[id] || []
      })
    }
    if (method === 'PATCH') {
      const body = await jsonBody(req)
      Object.assign(f, {
        status: body.status ?? f.status,
        assignee_id: body.assignee_id ?? f.assignee_id,
        assignee_name: body.assignee_id === u.id ? u.display : (body.assignee_id == null ? null : ('Staff#' + body.assignee_id)),
        internal_notes: body.internal_notes ?? f.internal_notes,
        priority: body.priority ?? f.priority,
        updated_at: nowIso()
      })
      return sendJSON(res, 200, { ...f, user: { id: f.user_id, email: f.user_email, display: f.user_display }, replies: db.feedbackReplies[id] || [] })
    }
    if (method === 'POST' && adminFbMatch[2] === '/reply') {
      const body = await jsonBody(req)
      const replyId = ++db.nextReplyId
      const reply = {
        id: replyId,
        feedback_id: id,
        from: 'staff',
        staff_id: u.id,
        staff_name: u.display,
        content_md: body.content_md || '',
        content_html: `<p>${(body.content_md || '').replace(/</g, '&lt;')}</p>`,
        created_at: nowIso()
      }
      db.feedbackReplies[id] = db.feedbackReplies[id] || []
      db.feedbackReplies[id].push(reply)
      if (body.transition_to) f.status = body.transition_to
      f.has_new_user_reply = false
      f.has_new_staff_reply = true
      f.updated_at = nowIso()
      // Notify the user if connected.
      if (f.user_id) broadcastUser(f.user_id, 'feedback.reply', { feedback_id: id, reply })
      return sendJSON(res, 201, { id: replyId, status: f.status, reply })
    }
  }

  // --- Admin: sessions ---
  if (path === '/api/admin/support/sessions' && method === 'GET') {
    const u = auth(req, ['admin', 'support'])
    if (!u || u === 'FORBIDDEN') return sendJSON(res, 403, { error: { code: 'FORBIDDEN', message: 'staff only' } })
    const state = url.searchParams.get('state') || 'all'
    let items = Object.values(db.sessions)
    if (state !== 'all') items = items.filter((s) => s.state === state)
    const now = Date.now()
    items = items.map((s) => ({
      ...s,
      wait_seconds: s.state === 'waiting' ? Math.floor((now - new Date(s.started_at).getTime()) / 1000) : 0
    }))
    return sendJSON(res, 200, { items })
  }
  const sessMatch = path.match(/^\/api\/admin\/support\/sessions\/([^/]+)(\/claim|\/transfer|\/close)?$/)
  if (sessMatch) {
    const u = auth(req, ['admin', 'support'])
    if (!u || u === 'FORBIDDEN') return sendJSON(res, 403, { error: { code: 'FORBIDDEN', message: 'staff only' } })
    const id = sessMatch[1]
    const s = db.sessions[id]
    if (!s) return sendJSON(res, 404, { error: { code: 'NOT_FOUND', message: 'not found' } })
    if (method === 'GET' && !sessMatch[2]) {
      return sendJSON(res, 200, {
        session_id: s.session_id, state: s.state,
        user: { id: s.user_id, email: s.user_email, display: s.user_display },
        assignee_id: s.assignee_id, assignee_name: s.assignee_name,
        started_at: s.started_at, ended_at: null, close_reason: null,
        messages: db.messages[id] || []
      })
    }
    if (method === 'POST' && sessMatch[2] === '/claim') {
      if (s.assignee_id && s.assignee_id !== u.id) return sendJSON(res, 409, { error: { code: 'ALREADY_CLAIMED', message: 'already claimed' } })
      s.assignee_id = u.id; s.assignee_name = u.display; s.state = 'active'
      broadcastStaff('session.claimed', { session_id: id, by: { staff_id: u.id, name: u.display } })
      return sendJSON(res, 200, s)
    }
    if (method === 'POST' && sessMatch[2] === '/transfer') {
      const body = await jsonBody(req)
      const toStaff = db.staff.find((x) => x.id === body.to_staff_id) || db.staff[0]
      s.assignee_id = toStaff.id; s.assignee_name = toStaff.display
      broadcastStaff('session.claimed', { session_id: id, by: { staff_id: toStaff.id, name: toStaff.display } })
      return sendJSON(res, 200, s)
    }
    if (method === 'POST' && sessMatch[2] === '/close') {
      s.state = 'closed'
      broadcastStaff('session.closed', { session_id: id, reason: 'resolved' })
      broadcastUser(s.user_id, 'session.closed', { reason: 'staff_end' })
      return sendJSON(res, 200, { ok: true })
    }
  }
  if (path === '/api/admin/support/staff' && method === 'GET') {
    const u = auth(req, ['admin', 'support'])
    if (!u || u === 'FORBIDDEN') return sendJSON(res, 403, { error: { code: 'FORBIDDEN', message: 'staff only' } })
    return sendJSON(res, 200, { items: db.staff })
  }

  sendJSON(res, 404, { error: { code: 'NOT_FOUND', message: `no mock route for ${method} ${path}` } })
})

// ---------- WebSocket ----------
const wssUser = new WebSocketServer({ noServer: true })
const wssStaff = new WebSocketServer({ noServer: true })

wssUser.on('connection', (ws, u) => {
  // Register
  if (!userConns.has(u.id)) userConns.set(u.id, new Set())
  userConns.get(u.id).add(ws)

  const session = getOrCreateSession(u.id, u.display || 'user')
  broadcastStaff('session.waiting', { session })

  sendFrame(ws, 'welcome', {
    session_id: session.session_id,
    agent: { mode: 'bot', name: 'usmanta bot', online: true },
    quick_replies: db.faq.map((f) => ({ id: f.id, question: f.question })),
    notice: '你好 👋，有什么可以帮你？'
  })

  ws.on('message', (raw) => {
    let frame
    try { frame = JSON.parse(raw.toString()) } catch { return }
    if (frame.type === 'ping') return sendFrame(ws, 'pong', {})
    if (frame.type === 'hello') return
    if (frame.type === 'message.send') {
      const msg = {
        msg_id: randomUUID(),
        session_id: session.session_id,
        from: 'user',
        kind: frame.payload.kind || 'text',
        content: frame.payload.content || '',
        attachment_url: frame.payload.attachment_url,
        ts: nowIso()
      }
      appendMessage(session.session_id, msg)
      sendFrame(ws, 'message.ack', { client_msg_id: frame.payload.client_msg_id, server_msg_id: msg.msg_id, status: 'delivered' })
      // Fan-out to staff.
      broadcastStaff('message.recv', msg)
      // If no staff claimed yet, keep it in bot mode and echo a canned reply.
      if (session.state === 'waiting') {
        setTimeout(() => {
          const bot = { msg_id: randomUUID(), session_id: session.session_id, from: 'bot', kind: 'text', content: '收到！请稍候，正在为你转接客服…', ts: nowIso() }
          appendMessage(session.session_id, bot)
          sendFrame(ws, 'message.recv', bot)
        }, 600)
      }
      return
    }
    if (frame.type === 'transfer.human') {
      session.state = 'waiting'
      broadcastStaff('session.waiting', { session })
      sendFrame(ws, 'agent.switched', { mode: 'human', staff_name: '等待接入…' })
      return
    }
    if (frame.type === 'typing') {
      broadcastStaff('typing', { session_id: session.session_id, from: 'user', typing: !!frame.payload.typing })
      return
    }
    if (frame.type === 'quick_reply.pick') {
      const faq = db.faq.find((f) => f.id === frame.payload.faq_id)
      if (faq) {
        const bot = { msg_id: randomUUID(), session_id: session.session_id, from: 'bot', kind: 'markdown', content: faq.answer_md, ts: nowIso() }
        appendMessage(session.session_id, bot)
        sendFrame(ws, 'message.recv', bot)
      }
      return
    }
  })

  ws.on('close', () => {
    userConns.get(u.id)?.delete(ws)
  })
})

wssStaff.on('connection', (ws, u) => {
  if (!staffConns.has(u.id)) staffConns.set(u.id, new Set())
  staffConns.get(u.id).add(ws)

  sendFrame(ws, 'welcome', {
    staff_id: u.id,
    stats: {
      waiting: Object.values(db.sessions).filter((s) => s.state === 'waiting').length,
      mine_active: Object.values(db.sessions).filter((s) => s.assignee_id === u.id && s.state === 'active').length
    }
  })

  ws.on('message', (raw) => {
    let frame
    try { frame = JSON.parse(raw.toString()) } catch { return }
    if (frame.type === 'ping') return sendFrame(ws, 'pong', {})
    if (frame.type === 'hello') return
    if (frame.type === 'claim') {
      const s = db.sessions[frame.payload.session_id]
      if (s) {
        s.assignee_id = u.id; s.assignee_name = u.display; s.state = 'active'
        broadcastStaff('session.claimed', { session_id: s.session_id, by: { staff_id: u.id, name: u.display } })
      }
      return
    }
    if (frame.type === 'message.send') {
      const sid = frame.payload.session_id
      const s = db.sessions[sid]
      if (!s) return sendFrame(ws, 'error', { code: 'SESSION_NOT_FOUND', message: 'no such session' })
      const msg = {
        msg_id: randomUUID(),
        session_id: sid,
        from: 'staff',
        staff_id: u.id,
        staff_name: u.display,
        kind: frame.payload.kind || 'text',
        content: frame.payload.content || '',
        attachment_url: frame.payload.attachment_url,
        ts: nowIso()
      }
      appendMessage(sid, msg)
      // Echo back to all staff & to the user.
      broadcastStaff('message.recv', msg)
      broadcastUser(s.user_id, 'message.recv', msg)
      return
    }
    if (frame.type === 'typing') {
      const sid = frame.payload.session_id
      const s = db.sessions[sid]
      if (s) broadcastUser(s.user_id, 'typing', { from: 'staff', typing: !!frame.payload.typing })
      return
    }
  })

  ws.on('close', () => {
    staffConns.get(u.id)?.delete(ws)
  })
})

server.on('upgrade', (req, socket, head) => {
  const url = new URL(req.url, 'http://x')
  const token = url.searchParams.get('token')
  const u = parseToken(token)
  if (!u) return socket.destroy()
  if (url.pathname === '/ws/support') {
    if (u.role !== 'user' && u.role !== 'admin' && u.role !== 'support') return socket.destroy()
    wssUser.handleUpgrade(req, socket, head, (ws) => wssUser.emit('connection', ws, u))
    return
  }
  if (url.pathname === '/ws/support/staff') {
    if (u.role !== 'admin' && u.role !== 'support') return socket.destroy()
    wssStaff.handleUpgrade(req, socket, head, (ws) => wssStaff.emit('connection', ws, u))
    return
  }
  socket.destroy()
})

server.listen(PORT, () => {
  console.log(`[mock-support] listening on http://127.0.0.1:${PORT}`)
  console.log('[mock-support] token examples:')
  console.log('  user:42:user:alice   (end-user)')
  console.log('  user:3:support:lily  (support agent)')
  console.log('  user:1:admin:zac     (admin)')
})
