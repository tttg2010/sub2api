package admin

import (
	"database/sql"
	"strconv"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/renewallog"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type RenewalLogHandler struct {
	store *renewallog.Store
	cfg   *config.Config
}

func NewRenewalLogHandler(db *sql.DB, cfg *config.Config) *RenewalLogHandler {
	return &RenewalLogHandler{store: renewallog.NewStore(db), cfg: cfg}
}
func (h *RenewalLogHandler) Summary(c *gin.Context) {
	summary, err := h.store.Summary(c.Request.Context())
	if err != nil {
		response.InternalError(c, "Unable to read renewal logs")
		return
	}
	response.Success(c, gin.H{"summary": summary, "enabled": h.cfg.TokenRefresh.Enabled,
		"check_interval_minutes":      h.cfg.TokenRefresh.CheckIntervalMinutes,
		"refresh_before_expiry_hours": h.cfg.TokenRefresh.RefreshBeforeExpiryHours, "retention_days": 90})
}
func parseRenewalLogFilter(c *gin.Context) (renewallog.Filter, bool) {
	page, size := response.ParsePagination(c)
	if page < 1 || page > 10000 || size < 1 || size > 100 {
		response.BadRequest(c, "Invalid pagination (maximum page_size 100)")
		return renewallog.Filter{}, false
	}
	f := renewallog.Filter{Page: page, Size: size, CycleID: c.Query("cycle_id"), Status: c.Query("status")}
	if f.CycleID != "" {
		if _, err := uuid.Parse(f.CycleID); err != nil {
			response.BadRequest(c, "Invalid cycle_id")
			return f, false
		}
	}
	if v := c.Query("account_id"); v != "" {
		id, err := strconv.ParseInt(v, 10, 64)
		if err != nil || id < 1 {
			response.BadRequest(c, "Invalid account_id")
			return f, false
		}
		f.AccountID = id
	}
	switch f.Status {
	case "", "success", "failed", "skipped", "not_due", "running", "interrupted":
	default:
		response.BadRequest(c, "Invalid status")
		return f, false
	}
	for key, target := range map[string]**time.Time{"start_time": &f.Start, "end_time": &f.End} {
		if v := c.Query(key); v != "" {
			t, err := time.Parse(time.RFC3339, v)
			if err != nil {
				response.BadRequest(c, "Invalid date: "+key)
				return f, false
			}
			*target = &t
		}
	}
	if f.Start != nil && f.End != nil && f.Start.After(*f.End) {
		response.BadRequest(c, "Start must not exceed end")
		return f, false
	}
	return f, true
}
func (h *RenewalLogHandler) Cycles(c *gin.Context) {
	f, ok := parseRenewalLogFilter(c)
	if !ok {
		return
	}
	page, err := h.store.Cycles(c.Request.Context(), f)
	if err != nil {
		response.InternalError(c, "Unable to read renewal cycles")
		return
	}
	response.Success(c, page)
}
func (h *RenewalLogHandler) Entries(c *gin.Context) {
	f, ok := parseRenewalLogFilter(c)
	if !ok {
		return
	}
	page, err := h.store.Entries(c.Request.Context(), f)
	if err != nil {
		response.InternalError(c, "Unable to read renewal account results")
		return
	}
	response.Success(c, page)
}
