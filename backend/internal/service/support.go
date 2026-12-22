package service

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

const (
	SupportFilePrefix = "/api/v1/support/files/"
	SupportMaxFile    = 5 << 20

	supportDailyFiles    = 40
	supportDailyFeedback = 30
)

var (
	ErrSupportNotFound = infraerrors.NotFound("SUPPORT_NOT_FOUND", "not found")
	ErrSupportClaimed  = infraerrors.Conflict("ALREADY_CLAIMED", "session already claimed")
	errSupportInvalid  = infraerrors.BadRequest("VALIDATION_FAILED", "invalid request")
	errSupportQuota    = infraerrors.TooManyRequests("RATE_LIMITED", "too many requests, please try again later")
)

type SupportService struct{ db *sql.DB }

func NewSupportService(db *sql.DB) *SupportService { return &SupportService{db: db} }

type SupportFeedbackInput struct {
	Type        string            `json:"type"`
	Title       string            `json:"title"`
	Content     string            `json:"content"`
	Attachments []string          `json:"attachments"`
	Meta        map[string]string `json:"meta"`
}

type SupportFeedback struct {
	ID              int64             `json:"id"`
	Type            string            `json:"type"`
	Title           string            `json:"title"`
	Content         string            `json:"content,omitempty"`
	Attachments     []string          `json:"attachments,omitempty"`
	Meta            map[string]string `json:"meta,omitempty"`
	Status          string            `json:"status"`
	Priority        string            `json:"priority"`
	UserID          int64             `json:"user_id"`
	UserEmail       string            `json:"user_email"`
	UserDisplay     string            `json:"user_display"`
	AssigneeID      *int64            `json:"assignee_id"`
	AssigneeName    *string           `json:"assignee_name"`
	HasNewUserReply bool              `json:"has_new_user_reply"`
	UnreadReply     bool              `json:"unread_reply"`
	CreatedAt       time.Time         `json:"created_at"`
	UpdatedAt       time.Time         `json:"updated_at"`
}

type SupportReply struct {
	ID        int64     `json:"id"`
	From      string    `json:"from"`
	StaffID   int64     `json:"staff_id,omitempty"`
	StaffName string    `json:"staff_name"`
	ContentMD string    `json:"content_md"`
	Content   string    `json:"content"`
	CreatedAt time.Time `json:"created_at"`
}

type SupportFeedbackFilter struct {
	Status, Type, Query string
	Assignee            *int64 // 0 = 未分配
	UnreadOnly          bool
	UserID              int64
	Page, PageSize      int
}

type SupportSession struct {
	SessionID    string    `json:"session_id"`
	UserID       int64     `json:"user_id"`
	UserEmail    string    `json:"user_email"`
	UserDisplay  string    `json:"user_display"`
	State        string    `json:"state"`
	AssigneeID   *int64    `json:"assignee_id"`
	AssigneeName *string   `json:"assignee_name"`
	Preview      string    `json:"last_message_preview"`
	LastAt       time.Time `json:"last_message_at"`
	StartedAt    time.Time `json:"started_at"`
	WaitSeconds  int64     `json:"wait_seconds"`
	UnreadStaff  int       `json:"unread_staff"`
}

type SupportMessage struct {
	MsgID         string    `json:"msg_id"`
	SessionID     string    `json:"session_id"`
	From          string    `json:"from"`
	StaffID       *int64    `json:"staff_id,omitempty"`
	StaffName     string    `json:"staff_name,omitempty"`
	Kind          string    `json:"kind"`
	Content       string    `json:"content"`
	AttachmentURL string    `json:"attachment_url,omitempty"`
	TS            time.Time `json:"ts"`
}

type SupportStaff struct {
	ID       int64  `json:"id"`
	Email    string `json:"email"`
	Username string `json:"username"`
	Display  string `json:"display"`
}

func oneOf(v string, allowed ...string) bool {
	for _, a := range allowed {
		if v == a {
			return true
		}
	}
	return false
}

func truncateRunes(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n])
	}
	return s
}

func lengthIn(s string, min, max int) bool {
	n := utf8.RuneCountInString(s)
	return n >= min && n <= max && utf8.ValidString(s) && !strings.ContainsRune(s, 0)
}

// ownsFile 只允许引用本人上传的附件，杜绝任意外链。
func (s *SupportService) ownsFile(ctx context.Context, userID int64, url string) bool {
	token, ok := strings.CutPrefix(url, SupportFilePrefix)
	if !ok {
		return false
	}
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT 1 FROM support_files WHERE token=$1 AND user_id=$2`, token, userID).Scan(&n)
	return err == nil
}

func (s *SupportService) SaveFile(ctx context.Context, userID int64, data []byte) (url, mime string, err error) {
	mime = http.DetectContentType(data)
	if len(data) == 0 || len(data) > SupportMaxFile || !oneOf(mime, "image/png", "image/jpeg", "image/gif", "image/webp") {
		return "", "", infraerrors.BadRequest("UNSUPPORTED_FILE", "only png/jpg/gif/webp up to 5MB")
	}
	var n int
	if err = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM support_files WHERE user_id=$1 AND created_at > NOW() - INTERVAL '1 day'`, userID).Scan(&n); err != nil {
		return "", "", err
	}
	if n >= supportDailyFiles {
		return "", "", errSupportQuota
	}
	b := make([]byte, 32)
	if _, err = rand.Read(b); err != nil {
		return "", "", err
	}
	token := hex.EncodeToString(b)
	_, err = s.db.ExecContext(ctx, `INSERT INTO support_files(token,user_id,mime,size,data) VALUES($1,$2,$3,$4,$5)`, token, userID, mime, len(data), data)
	return SupportFilePrefix + token, mime, err
}

func (s *SupportService) File(ctx context.Context, token string) (data []byte, mime string, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT data,mime FROM support_files WHERE token=$1`, token).Scan(&data, &mime)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrSupportNotFound
	}
	return
}

func (s *SupportService) CreateFeedback(ctx context.Context, userID int64, in SupportFeedbackInput) (id int64, created time.Time, err error) {
	in.Title, in.Content = strings.TrimSpace(in.Title), strings.TrimSpace(in.Content)
	if !oneOf(in.Type, "bug", "feature", "performance", "other") || !lengthIn(in.Title, 1, 160) || !lengthIn(in.Content, 1, 2000) || len(in.Attachments) > 4 {
		return 0, created, errSupportInvalid
	}
	for _, u := range in.Attachments {
		if !s.ownsFile(ctx, userID, u) {
			return 0, created, errSupportInvalid
		}
	}
	var n int
	if err = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM support_feedback WHERE user_id=$1 AND created_at > NOW() - INTERVAL '1 day'`, userID).Scan(&n); err != nil {
		return
	}
	if n >= supportDailyFeedback {
		return 0, created, errSupportQuota
	}
	meta := map[string]string{}
	for _, k := range []string{"url", "ua", "viewport", "locale", "app_version"} {
		if v := in.Meta[k]; v != "" {
			meta[k] = truncateRunes(v, 500)
		}
	}
	if in.Attachments == nil {
		in.Attachments = []string{}
	}
	att, _ := json.Marshal(in.Attachments)
	mj, _ := json.Marshal(meta)
	err = s.db.QueryRowContext(ctx, `INSERT INTO support_feedback(user_id,type,title,content,attachments,meta) VALUES($1,$2,$3,$4,$5,$6) RETURNING id,created_at`,
		userID, in.Type, in.Title, in.Content, string(att), string(mj)).Scan(&id, &created)
	return
}

const feedbackSelect = `SELECT f.id,f.type,f.title,f.content,f.attachments,f.meta,f.status,f.priority,f.user_id,
 COALESCE(u.email,''),COALESCE(NULLIF(u.username,''),u.email,''),f.assignee_id,
 NULLIF(COALESCE(NULLIF(a.username,''),a.email,''),''),f.has_new_user_reply,f.has_new_staff_reply,f.created_at,f.updated_at
 FROM support_feedback f LEFT JOIN users u ON u.id=f.user_id LEFT JOIN users a ON a.id=f.assignee_id `

func scanFeedback(row interface{ Scan(...any) error }) (*SupportFeedback, error) {
	var f SupportFeedback
	var att, meta []byte
	if err := row.Scan(&f.ID, &f.Type, &f.Title, &f.Content, &att, &meta, &f.Status, &f.Priority, &f.UserID,
		&f.UserEmail, &f.UserDisplay, &f.AssigneeID, &f.AssigneeName, &f.HasNewUserReply, &f.UnreadReply, &f.CreatedAt, &f.UpdatedAt); err != nil {
		return nil, err
	}
	_ = json.Unmarshal(att, &f.Attachments)
	_ = json.Unmarshal(meta, &f.Meta)
	return &f, nil
}

func (s *SupportService) ListFeedback(ctx context.Context, f SupportFeedbackFilter) ([]*SupportFeedback, int, error) {
	where, args := []string{"TRUE"}, []any{}
	add := func(cond string, v any) {
		args = append(args, v)
		where = append(where, strings.ReplaceAll(cond, "?", "$"+strconv.Itoa(len(args))))
	}
	if f.UserID > 0 {
		add("f.user_id=?", f.UserID)
	}
	if f.Status != "" {
		add("f.status=?", f.Status)
	}
	if f.Type != "" {
		add("f.type=?", f.Type)
	}
	if f.Query != "" {
		add("(POSITION(LOWER(?) IN LOWER(f.title))>0 OR POSITION(LOWER(?) IN LOWER(f.content))>0)", f.Query)
	}
	if f.Assignee != nil {
		if *f.Assignee == 0 {
			where = append(where, "f.assignee_id IS NULL")
		} else {
			add("f.assignee_id=?", *f.Assignee)
		}
	}
	if f.UnreadOnly {
		where = append(where, "f.has_new_user_reply")
	}
	cond := " WHERE " + strings.Join(where, " AND ")
	var total int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM support_feedback f`+cond, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	if f.Page < 1 || f.Page > 100000 {
		f.Page = 1
	}
	if f.PageSize < 1 || f.PageSize > 100 {
		f.PageSize = 20
	}
	args = append(args, f.PageSize, (f.Page-1)*f.PageSize)
	rows, err := s.db.QueryContext(ctx, feedbackSelect+cond+" ORDER BY f.updated_at DESC, f.id DESC LIMIT $"+strconv.Itoa(len(args)-1)+" OFFSET $"+strconv.Itoa(len(args)), args...)
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = rows.Close() }()
	items := []*SupportFeedback{}
	for rows.Next() {
		it, err := scanFeedback(rows)
		if err != nil {
			return nil, 0, err
		}
		it.Content, it.Attachments, it.Meta = "", nil, nil
		items = append(items, it)
	}
	return items, total, rows.Err()
}

func (s *SupportService) StatusCounts(ctx context.Context) (map[string]int, error) {
	out := map[string]int{"pending": 0, "processing": 0, "replied": 0, "closed": 0}
	rows, err := s.db.QueryContext(ctx, `SELECT status,COUNT(*) FROM support_feedback GROUP BY status`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var k string
		var n int
		if err := rows.Scan(&k, &n); err != nil {
			return nil, err
		}
		out[k] = n
	}
	return out, rows.Err()
}

// Feedback 返回详情；userID>0 时限定为本人工单。
func (s *SupportService) Feedback(ctx context.Context, id, userID int64) (*SupportFeedback, []SupportReply, string, error) {
	f, err := scanFeedback(s.db.QueryRowContext(ctx, feedbackSelect+` WHERE f.id=$1 AND ($2::bigint=0 OR f.user_id=$2::bigint)`, id, userID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil, "", ErrSupportNotFound
	} else if err != nil {
		return nil, nil, "", err
	}
	var notes string
	if err := s.db.QueryRowContext(ctx, `SELECT internal_notes FROM support_feedback WHERE id=$1`, id).Scan(&notes); err != nil {
		return nil, nil, "", err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT r.id,r.staff_id,COALESCE(NULLIF(u.username,''),'客服'),r.content_md,r.created_at
		FROM support_feedback_replies r LEFT JOIN users u ON u.id=r.staff_id WHERE r.feedback_id=$1 ORDER BY r.id`, id)
	if err != nil {
		return nil, nil, "", err
	}
	defer func() { _ = rows.Close() }()
	replies := []SupportReply{}
	for rows.Next() {
		r := SupportReply{From: "staff"}
		if err := rows.Scan(&r.ID, &r.StaffID, &r.StaffName, &r.ContentMD, &r.CreatedAt); err != nil {
			return nil, nil, "", err
		}
		r.Content = r.ContentMD
		replies = append(replies, r)
	}
	return f, replies, notes, rows.Err()
}

func (s *SupportService) MarkFeedbackRead(ctx context.Context, id, userID int64) error {
	_, err := s.db.ExecContext(ctx, `UPDATE support_feedback SET has_new_staff_reply=FALSE WHERE id=$1 AND user_id=$2`, id, userID)
	return err
}

func (s *SupportService) Reply(ctx context.Context, id, staffID int64, content, transition string) (*SupportReply, string, error) {
	content = strings.TrimSpace(content)
	if !lengthIn(content, 1, 8000) || !oneOf(transition, "", "pending", "processing", "replied", "closed") {
		return nil, "", errSupportInvalid
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, "", err
	}
	defer func() { _ = tx.Rollback() }()
	var status string
	err = tx.QueryRowContext(ctx, `UPDATE support_feedback SET status=COALESCE(NULLIF($2,''),status),has_new_user_reply=FALSE,
		has_new_staff_reply=TRUE,assignee_id=COALESCE(assignee_id,$3),updated_at=NOW() WHERE id=$1 RETURNING status`, id, transition, staffID).Scan(&status)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, "", ErrSupportNotFound
	} else if err != nil {
		return nil, "", err
	}
	r := &SupportReply{From: "staff", StaffID: staffID, ContentMD: content, Content: content}
	if err := tx.QueryRowContext(ctx, `INSERT INTO support_feedback_replies(feedback_id,staff_id,content_md) VALUES($1,$2,$3) RETURNING id,created_at`,
		id, staffID, content).Scan(&r.ID, &r.CreatedAt); err != nil {
		return nil, "", err
	}
	r.StaffName = s.DisplayName(ctx, staffID)
	return r, status, tx.Commit()
}

type SupportPatch struct {
	Status        *string `json:"status"`
	Priority      *string `json:"priority"`
	AssigneeID    *int64  `json:"assignee_id"`
	InternalNotes *string `json:"internal_notes"`
}

func (s *SupportService) Patch(ctx context.Context, id int64, p SupportPatch) error {
	if (p.Status != nil && !oneOf(*p.Status, "pending", "processing", "replied", "closed")) ||
		(p.Priority != nil && !oneOf(*p.Priority, "low", "normal", "high", "urgent")) ||
		(p.InternalNotes != nil && !lengthIn(*p.InternalNotes, 0, 4000)) ||
		(p.AssigneeID != nil && *p.AssigneeID != 0 && !s.IsStaff(ctx, *p.AssigneeID)) {
		return errSupportInvalid
	}
	res, err := s.db.ExecContext(ctx, `UPDATE support_feedback SET status=COALESCE($2,status),priority=COALESCE($3,priority),
		assignee_id=CASE WHEN $4::bigint IS NULL THEN assignee_id ELSE NULLIF($4::bigint,0) END,
		internal_notes=COALESCE($5,internal_notes),updated_at=NOW() WHERE id=$1`, id, p.Status, p.Priority, p.AssigneeID, p.InternalNotes)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrSupportNotFound
	}
	return nil
}

// IsStaff 每次都查库，使撤销客服角色对长连接立即生效。
func (s *SupportService) IsStaff(ctx context.Context, userID int64) bool {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT 1 FROM users WHERE id=$1 AND role IN ('admin','support') AND status='active' AND deleted_at IS NULL`, userID).Scan(&n)
	return err == nil
}

func (s *SupportService) DisplayName(ctx context.Context, userID int64) string {
	var name string
	_ = s.db.QueryRowContext(ctx, `SELECT COALESCE(username,'') FROM users WHERE id=$1`, userID).Scan(&name)
	if name == "" {
		return "客服"
	}
	return name
}

func (s *SupportService) Staff(ctx context.Context) ([]SupportStaff, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,email,COALESCE(username,'') FROM users WHERE role IN ('admin','support') AND status='active' AND deleted_at IS NULL ORDER BY id LIMIT 200`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []SupportStaff{}
	for rows.Next() {
		var u SupportStaff
		if err := rows.Scan(&u.ID, &u.Email, &u.Username); err != nil {
			return nil, err
		}
		u.Display = u.Username
		if u.Display == "" {
			u.Display = u.Email
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

const sessionSelect = `SELECT s.id,s.user_id,COALESCE(u.email,''),COALESCE(NULLIF(u.username,''),u.email,''),s.state,s.assignee_id,
 NULLIF(COALESCE(NULLIF(a.username,''),a.email,''),''),s.last_preview,s.last_message_at,s.started_at,s.unread_staff
 FROM support_sessions s LEFT JOIN users u ON u.id=s.user_id LEFT JOIN users a ON a.id=s.assignee_id `

func scanSession(row interface{ Scan(...any) error }) (*SupportSession, error) {
	var x SupportSession
	var id int64
	if err := row.Scan(&id, &x.UserID, &x.UserEmail, &x.UserDisplay, &x.State, &x.AssigneeID, &x.AssigneeName, &x.Preview, &x.LastAt, &x.StartedAt, &x.UnreadStaff); err != nil {
		return nil, err
	}
	x.SessionID = strconv.FormatInt(id, 10)
	if x.State == "waiting" {
		x.WaitSeconds = int64(time.Since(x.StartedAt).Seconds())
	}
	return &x, nil
}

func (s *SupportService) Sessions(ctx context.Context, state string) ([]*SupportSession, error) {
	if !oneOf(state, "waiting", "active", "closed") {
		state = ""
	}
	rows, err := s.db.QueryContext(ctx, sessionSelect+` WHERE (($1='' AND s.state<>'closed') OR s.state=$1) ORDER BY s.last_message_at DESC LIMIT 200`, state)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []*SupportSession{}
	for rows.Next() {
		x, err := scanSession(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

func (s *SupportService) Session(ctx context.Context, id int64) (*SupportSession, error) {
	x, err := scanSession(s.db.QueryRowContext(ctx, sessionSelect+` WHERE s.id=$1`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrSupportNotFound
	}
	return x, err
}

func (s *SupportService) OpenSessionID(ctx context.Context, userID int64) int64 {
	var id int64
	_ = s.db.QueryRowContext(ctx, `SELECT id FROM support_sessions WHERE user_id=$1 AND state<>'closed'`, userID).Scan(&id)
	return id
}

// Messages 返回最近 limit 条，按时间正序。
func (s *SupportService) Messages(ctx context.Context, sessionID int64, limit int) ([]SupportMessage, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT * FROM (SELECT m.id,m.session_id,m.sender,m.staff_id,COALESCE(u.username,''),m.kind,m.content,m.attachment_url,m.created_at
		FROM support_messages m LEFT JOIN users u ON u.id=m.staff_id WHERE m.session_id=$1 ORDER BY m.id DESC LIMIT $2) t ORDER BY 1`, sessionID, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []SupportMessage{}
	for rows.Next() {
		var m SupportMessage
		var id, sid int64
		if err := rows.Scan(&id, &sid, &m.From, &m.StaffID, &m.StaffName, &m.Kind, &m.Content, &m.AttachmentURL, &m.TS); err != nil {
			return nil, err
		}
		m.MsgID, m.SessionID = strconv.FormatInt(id, 10), strconv.FormatInt(sid, 10)
		out = append(out, m)
	}
	return out, rows.Err()
}

// AddMessage 写入消息。staffID=0 表示用户消息，此时没有未结束会话会自动创建；
// 坐席回复等待中的会话即视为接管。
func (s *SupportService) AddMessage(ctx context.Context, sessionID, userID, staffID int64, kind, content, attachment string) (*SupportMessage, bool, error) {
	content = strings.TrimSpace(content)
	if kind == "" {
		kind = "text"
	}
	if !oneOf(kind, "text", "image") || !lengthIn(content, 0, 2000) || (content == "" && attachment == "") {
		return nil, false, errSupportInvalid
	}
	uploader := userID
	if staffID > 0 {
		uploader = staffID
	}
	if attachment != "" && !s.ownsFile(ctx, uploader, attachment) {
		return nil, false, errSupportInvalid
	}
	created := false
	if staffID == 0 {
		res, err := s.db.ExecContext(ctx, `INSERT INTO support_sessions(user_id) VALUES($1) ON CONFLICT (user_id) WHERE state <> 'closed' DO NOTHING`, userID)
		if err != nil {
			return nil, false, err
		}
		n, _ := res.RowsAffected()
		created = n > 0
		sessionID = s.OpenSessionID(ctx, userID)
	}
	preview := truncateRunes(content, 80)
	if preview == "" {
		preview = "[图片]"
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.ExecContext(ctx, `UPDATE support_sessions SET last_preview=$2,last_message_at=NOW(),
		unread_staff=CASE WHEN $3::bigint=0 THEN unread_staff+1 ELSE 0 END,
		assignee_id=COALESCE(assignee_id,NULLIF($3::bigint,0)),
		state=CASE WHEN $3::bigint=0 THEN state ELSE 'active' END
		WHERE id=$1 AND state<>'closed'`, sessionID, preview, staffID)
	if err != nil {
		return nil, false, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, false, ErrSupportNotFound
	}
	m := &SupportMessage{SessionID: strconv.FormatInt(sessionID, 10), From: "user", Kind: kind, Content: content, AttachmentURL: attachment}
	if staffID > 0 {
		m.From, m.StaffID, m.StaffName = "staff", &staffID, s.DisplayName(ctx, staffID)
	}
	var id int64
	if err := tx.QueryRowContext(ctx, `INSERT INTO support_messages(session_id,sender,staff_id,kind,content,attachment_url) VALUES($1,$2,$3,$4,$5,$6) RETURNING id,created_at`,
		sessionID, m.From, m.StaffID, kind, content, attachment).Scan(&id, &m.TS); err != nil {
		return nil, false, err
	}
	m.MsgID = strconv.FormatInt(id, 10)
	return m, created, tx.Commit()
}

func (s *SupportService) MarkSessionRead(ctx context.Context, id int64) {
	_, _ = s.db.ExecContext(ctx, `UPDATE support_sessions SET unread_staff=0 WHERE id=$1`, id)
}

func (s *SupportService) Claim(ctx context.Context, id, staffID int64) (*SupportSession, error) {
	res, err := s.db.ExecContext(ctx, `UPDATE support_sessions SET assignee_id=$2,state='active' WHERE id=$1 AND state<>'closed' AND (assignee_id IS NULL OR assignee_id=$2)`, id, staffID)
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, ErrSupportClaimed
	}
	return s.Session(ctx, id)
}

func (s *SupportService) Transfer(ctx context.Context, id, to int64) (*SupportSession, error) {
	if !s.IsStaff(ctx, to) {
		return nil, errSupportInvalid
	}
	res, err := s.db.ExecContext(ctx, `UPDATE support_sessions SET assignee_id=$2,state='active' WHERE id=$1 AND state<>'closed'`, id, to)
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, ErrSupportNotFound
	}
	return s.Session(ctx, id)
}

func (s *SupportService) Close(ctx context.Context, id int64, reason string) (*SupportSession, error) {
	if _, err := s.db.ExecContext(ctx, `UPDATE support_sessions SET state='closed',close_reason=$2,ended_at=NOW() WHERE id=$1 AND state<>'closed'`, id, truncateRunes(reason, 60)); err != nil {
		return nil, err
	}
	return s.Session(ctx, id)
}
