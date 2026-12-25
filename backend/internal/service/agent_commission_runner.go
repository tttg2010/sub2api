package service

import (
	"context"
	"log/slog"
	"sync"
	"time"
)

// AgentCommissionRunner 周期性地执行 T+1 日结：每隔 settleInterval 检查一次，
// 判断是否已进入「北京时间次日 10:00」。若是，则结算昨日的待入账事件。
//
// 本地互斥避免同一 runner 重入；跨进程结算由 repository 的事务锁串行化，
// 账单、钱包和事件入账标记在同一事务内提交。
type AgentCommissionRunner struct {
	svc         *AgentCommissionService
	interval    time.Duration
	settleHour  int
	dryRun      bool
	mu          sync.Mutex
	lastRun     time.Time
	lifecycleMu sync.Mutex
	started     bool
	stopped     bool
	cancel      context.CancelFunc
	done        chan struct{}
}

// NewAgentCommissionRunner 组装 runner；interval 推荐 ≤ 5 分钟便于观察。
// settleHour 取值 0..23，对应 Asia/Shanghai 的小时数；<=0 时取默认 10。
func NewAgentCommissionRunner(svc *AgentCommissionService, interval time.Duration, settleHour int) *AgentCommissionRunner {
	if interval <= 0 {
		interval = 5 * time.Minute
	}
	if settleHour <= 0 || settleHour > 23 {
		settleHour = 10
	}
	return &AgentCommissionRunner{
		svc:        svc,
		interval:   interval,
		settleHour: settleHour,
	}
}

// SetDryRun true 时只打印日志不写入；用于影子结算阶段。
func (r *AgentCommissionRunner) SetDryRun(v bool) {
	if r == nil {
		return
	}
	r.mu.Lock()
	r.dryRun = v
	r.mu.Unlock()
}

// Start 立即在后台执行一次，并开启定时任务。
func (r *AgentCommissionRunner) Start(ctx context.Context) {
	if r == nil || r.svc == nil {
		return
	}
	r.lifecycleMu.Lock()
	if r.started || r.stopped {
		r.lifecycleMu.Unlock()
		return
	}
	runCtx, cancel := context.WithCancel(ctx)
	r.cancel = cancel
	r.done = make(chan struct{})
	r.started = true
	done := r.done
	r.lifecycleMu.Unlock()
	go func() {
		defer close(done)
		defer cancel()
		ticker := time.NewTicker(r.interval)
		defer ticker.Stop()
		r.RunOnce(runCtx)
		for {
			select {
			case <-runCtx.Done():
				return
			case <-ticker.C:
				r.RunOnce(runCtx)
			}
		}
	}()
}

// Stop cancels in-flight work and joins the loop before database cleanup.
// Concurrent calls and stopping before Start are safe; a stopped runner cannot restart.
func (r *AgentCommissionRunner) Stop() {
	if r == nil {
		return
	}
	r.lifecycleMu.Lock()
	r.stopped = true
	cancel, done := r.cancel, r.done
	r.lifecycleMu.Unlock()
	if cancel != nil {
		cancel()
	}
	if done != nil {
		<-done
	}
}

// RunOnce 判定是否已跨过「昨日业务日 + settleHour」，并执行结算。
// 为了避免重复，同一个业务日只跑一次成功结算；失败后下一次 tick 会再尝试。
func (r *AgentCommissionRunner) RunOnce(ctx context.Context) {
	if r == nil || r.svc == nil || ctx.Err() != nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if ctx.Err() != nil || !r.svc.IsEnabled(ctx) || ctx.Err() != nil {
		return
	}

	now := time.Now()
	yesterday := startOfDayInShanghai(now).Add(-24 * time.Hour)
	// 还没到 settleHour 之前不结算昨日。
	loc, err := time.LoadLocation(AgentSettlementTimeZone)
	if err != nil {
		loc = time.FixedZone("CST", 8*3600)
	}
	nowLocal := now.In(loc)
	settleAt := time.Date(nowLocal.Year(), nowLocal.Month(), nowLocal.Day(),
		r.settleHour, 0, 0, 0, loc)
	if nowLocal.Before(settleAt) {
		return
	}
	// 同一业务日成功结算过，跳过。
	if !r.lastRun.IsZero() && r.lastRun.Format("2006-01-02") == yesterday.Format("2006-01-02") {
		return
	}
	if r.dryRun {
		slog.Info("agent commission dry-run settle", "service_day", yesterday.Format("2006-01-02"))
		r.lastRun = yesterday
		return
	}
	posted, err := r.svc.Settle(ctx, yesterday)
	if err != nil {
		// Every failure rolls back the complete settlement. A uniqueness error
		// is not proof of success; leave lastRun unchanged so the job can retry.
		slog.Warn("agent commission settle failed",
			"service_day", yesterday.Format("2006-01-02"), "err", err)
		return
	}
	r.lastRun = yesterday
	slog.Info("agent commission settle ok",
		"service_day", yesterday.Format("2006-01-02"), "statements", posted)
}

// ProvideAgentCommissionRunner 供 wire 组装，默认 10 分钟间隔，10:00 结算。
// 调用方启动后请记得在关停时调用 Stop。
func ProvideAgentCommissionRunner(svc *AgentCommissionService) *AgentCommissionRunner {
	return NewAgentCommissionRunner(svc, 10*time.Minute, 10)
}
