package handler

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
)

const (
	supportWSProtocol   = "sub2api-support"
	supportWSReadLimit  = 16 << 10
	supportWSIdle       = 90 * time.Second // 客户端每 30s 发一次 ping
	supportWSWriteWait  = 10 * time.Second
	supportWSMaxPerUser = 5
	supportWSBurst      = 20 // 每 10 秒允许的业务帧数
)

// 默认 CheckOrigin 要求同源。
var supportUpgrader = websocket.Upgrader{Subprotocols: []string{supportWSProtocol}}

type supportConn struct {
	userID int64
	send   chan []byte
	ws     *websocket.Conn
}

// supportHub 单进程内的连接表；多实例部署时需换成 Redis 发布订阅。
type supportHub struct {
	mu    sync.RWMutex
	users map[int64]map[*supportConn]struct{}
	staff map[int64]map[*supportConn]struct{}
}

func newSupportHub() *supportHub {
	return &supportHub{users: map[int64]map[*supportConn]struct{}{}, staff: map[int64]map[*supportConn]struct{}{}}
}

func (h *supportHub) add(m map[int64]map[*supportConn]struct{}, c *supportConn) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(m[c.userID]) >= supportWSMaxPerUser {
		return false
	}
	if m[c.userID] == nil {
		m[c.userID] = map[*supportConn]struct{}{}
	}
	m[c.userID][c] = struct{}{}
	return true
}

func (h *supportHub) remove(m map[int64]map[*supportConn]struct{}, c *supportConn) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(m[c.userID], c)
	if len(m[c.userID]) == 0 {
		delete(m, c.userID)
	}
}

func (h *supportHub) onlineStaff() int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.staff)
}

func supportFrame(kind string, payload any) []byte {
	b, _ := json.Marshal(gin.H{"type": kind, "payload": payload, "ts": time.Now().UTC()})
	return b
}

func (c *supportConn) push(b []byte) {
	select {
	case c.send <- b:
	default: // 对端过慢，断开让其重连拉历史
		_ = c.ws.Close()
	}
}

func (h *supportHub) toUser(userID int64, kind string, payload any) {
	b := supportFrame(kind, payload)
	h.mu.RLock()
	defer h.mu.RUnlock()
	for c := range h.users[userID] {
		c.push(b)
	}
}

func (h *supportHub) toStaff(kind string, payload any) {
	b := supportFrame(kind, payload)
	h.mu.RLock()
	defer h.mu.RUnlock()
	for _, set := range h.staff {
		for c := range set {
			c.push(b)
		}
	}
}

func (h *SupportHandler) announceAssignee(_ context.Context, s *service.SupportSession) {
	if s.AssigneeID == nil {
		return
	}
	name := "客服"
	if s.AssigneeName != nil && !strings.Contains(*s.AssigneeName, "@") {
		name = *s.AssigneeName
	}
	h.hub.toStaff("session.claimed", gin.H{"session_id": s.SessionID, "by": gin.H{"staff_id": *s.AssigneeID, "name": name}})
	h.hub.toUser(s.UserID, "agent.switched", gin.H{"mode": "human", "staff_name": name})
}

type supportInbound struct {
	Type    string `json:"type"`
	Payload struct {
		SessionID     string `json:"session_id"`
		Content       string `json:"content"`
		Kind          string `json:"kind"`
		AttachmentURL string `json:"attachment_url"`
		ClientMsgID   string `json:"client_msg_id"`
		Typing        bool   `json:"typing"`
	} `json:"payload"`
}

// serve 运行读写循环；welcome 在注册后、读取前发送。
func (h *SupportHandler) serve(c *gin.Context, set map[int64]map[*supportConn]struct{}, allowed func(int64) bool, welcome func(*supportConn), on func(*supportConn, supportInbound)) {
	ws, err := supportUpgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		return
	}
	conn := &supportConn{userID: supportUser(c), send: make(chan []byte, 64), ws: ws}
	if !h.hub.add(set, conn) {
		_ = ws.Close()
		return
	}
	done := make(chan struct{})
	go func() {
		for {
			select {
			case b := <-conn.send:
				_ = ws.SetWriteDeadline(time.Now().Add(supportWSWriteWait))
				if ws.WriteMessage(websocket.TextMessage, b) != nil {
					_ = ws.Close()
					return
				}
			case <-done:
				return
			}
		}
	}()
	defer func() {
		h.hub.remove(set, conn)
		close(done)
		_ = ws.Close()
	}()

	ws.SetReadLimit(supportWSReadLimit)
	welcome(conn)
	window, used := time.Now(), 0
	for {
		_ = ws.SetReadDeadline(time.Now().Add(supportWSIdle))
		_, raw, err := ws.ReadMessage()
		if err != nil {
			return
		}
		var in supportInbound
		if json.Unmarshal(raw, &in) != nil {
			continue
		}
		if in.Type == "ping" {
			if !allowed(conn.userID) {
				return
			}
			conn.push(supportFrame("pong", gin.H{}))
			continue
		}
		if time.Since(window) > 10*time.Second {
			window, used = time.Now(), 0
		}
		if used++; used > supportWSBurst {
			if in.Type == "message.send" {
				conn.push(supportFrame("error", gin.H{"code": "RATE_LIMITED", "message": "发送过快，请稍后再试"}))
			}
			continue
		}
		on(conn, in)
	}
}

func (h *SupportHandler) UserWS(c *gin.Context) {
	ctx := context.WithoutCancel(c.Request.Context())
	h.serve(c, h.hub.users, func(int64) bool { return true }, func(conn *supportConn) {
		sid := h.svc.OpenSessionID(ctx, conn.userID)
		conn.push(supportFrame("welcome", gin.H{
			"session_id":    strconv.FormatInt(sid, 10),
			"agent":         gin.H{"mode": "human", "name": "在线客服", "online": h.hub.onlineStaff() > 0},
			"quick_replies": []any{},
		}))
		msgs := []service.SupportMessage{}
		if sid > 0 {
			msgs, _ = h.svc.Messages(ctx, sid, 100)
		}
		for i := range msgs {
			msgs[i].StaffID = nil
		}
		conn.push(supportFrame("history.chunk", gin.H{"items": msgs, "has_more": false}))
	}, func(conn *supportConn, in supportInbound) {
		p := in.Payload
		switch in.Type {
		case "message.send":
			m, created, err := h.svc.AddMessage(ctx, 0, conn.userID, 0, p.Kind, p.Content, p.AttachmentURL)
			if err != nil {
				conn.push(supportFrame("message.ack", gin.H{"client_msg_id": p.ClientMsgID, "status": "failed"}))
				return
			}
			conn.push(supportFrame("message.ack", gin.H{"client_msg_id": p.ClientMsgID, "server_msg_id": m.MsgID, "status": "delivered"}))
			id, _ := strconv.ParseInt(m.SessionID, 10, 64)
			// 先推会话再推消息，新会话才能出现在坐席列表里
			if s, err := h.svc.Session(ctx, id); err == nil && (created || s.State == "waiting") {
				h.hub.toStaff("session.waiting", gin.H{"session": s})
			}
			h.hub.toStaff("message.recv", m)
		case "typing":
			if sid := h.svc.OpenSessionID(ctx, conn.userID); sid > 0 {
				h.hub.toStaff("typing", gin.H{"session_id": strconv.FormatInt(sid, 10), "typing": p.Typing})
			}
		}
	})
}

func (h *SupportHandler) StaffWS(c *gin.Context) {
	ctx := context.WithoutCancel(c.Request.Context())
	h.serve(c, h.hub.staff, func(id int64) bool { return h.svc.IsStaff(ctx, id) }, func(conn *supportConn) {
		conn.push(supportFrame("welcome", gin.H{"staff_id": conn.userID}))
	}, func(conn *supportConn, in supportInbound) {
		if !h.svc.IsStaff(ctx, conn.userID) {
			_ = conn.ws.Close()
			return
		}
		p := in.Payload
		sid, err := strconv.ParseInt(p.SessionID, 10, 64)
		if err != nil {
			return
		}
		s, err := h.svc.Session(ctx, sid)
		if err != nil {
			return
		}
		switch in.Type {
		case "message.send":
			waiting := s.State == "waiting"
			m, _, err := h.svc.AddMessage(ctx, sid, s.UserID, conn.userID, p.Kind, p.Content, p.AttachmentURL)
			if err != nil {
				conn.push(supportFrame("error", gin.H{"code": "SEND_FAILED", "message": "发送失败，会话可能已结束"}))
				return
			}
			if waiting {
				if now, err := h.svc.Session(ctx, sid); err == nil {
					h.announceAssignee(ctx, now)
				}
			}
			h.hub.toStaff("message.recv", m)
			out := *m
			out.StaffID = nil
			h.hub.toUser(s.UserID, "message.recv", out)
		case "typing":
			h.hub.toUser(s.UserID, "typing", gin.H{"from": "staff", "typing": p.Typing})
		}
	})
}
