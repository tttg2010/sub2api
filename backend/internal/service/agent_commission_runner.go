package service

import (
	"context"
	"log/slog"
	"strings"
	"sync"
	"time"
)

// AgentCommissionRunner 周期性地执行 T+1 日结：每隔 settleInterval 检查一次，
// 判断是否已进入「北京时间次日 10:00」。若是，则结算昨日的待入账事件。
//
// 生产部署只需启动一次；多实例时应结合 schema 中 agent_daily_statements 的
// 唯一键（agent + service_day + currency + revision）防重，服务层再提供分布式
// 锁即可。本实现仅做了本地互斥，避免同一进程里的两个 ticker 并行跑。
type AgentCommissionRunner struct {
	svc            *AgentCommissionService
	interval       time.Duration
	settleHour     int
	dryRun         bool
	mu             sync.Mutex
	lastRun        time.Time
	onceStop       sync.Once
	stop           chan struct{}
	runningCounter int32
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
		stop:       make(chan struct{}),
	}
}

// SetDryRun true 时只打印日志不写入；用于影子结算阶段。
func (r *AgentCommissionRunner) SetDryRun(v bool) {
	if r == nil {
		return
	}
	r.dryRun = v
}

// Start 立即在后台执行一次，并开启定时任务。
func (r *AgentCommissionRunner) Start(ctx context.Context) {
	if r == nil || r.svc == nil {
		return
	}
	go func() {
		ticker := time.NewTicker(r.interval)
		defer ticker.Stop()
		r.RunOnce(ctx)
		for {
			select {
			case <-ctx.Done():
				return
			case <-r.stop:
				return
			case <-ticker.C:
				r.RunOnce(ctx)
			}
		}
	}()
}

// Stop 终止后台循环；重复调用安全。
func (r *AgentCommissionRunner) Stop() {
	if r == nil {
		return
	}
	r.onceStop.Do(func() { close(r.stop) })
}

// RunOnce 判定是否已跨过「昨日业务日 + settleHour」，并执行结算。
// 为了避免重复，同一个业务日只跑一次成功结算；失败后下一次 tick 会再尝试。
func (r *AgentCommissionRunner) RunOnce(ctx context.Context) {
	if r == nil || r.svc == nil || !r.svc.IsEnabled(ctx) {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()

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
		// 「已存在同日账」视为幂等成功：进程重启后 lastRun 清零，命中 unique
		// 冲突时视为已结算过。NextStatementRevision 保证补结 revision 一定递增，
		// 真正的冲突只会发生在"已有事件被别的进程同时结算"的罕见竞态，
		// 两边结果一致即可继续。
		msg := strings.ToLower(err.Error())
		if strings.Contains(msg, "duplicate key") ||
			strings.Contains(msg, "agent_daily_statements_unique") ||
			strings.Contains(msg, "agent_wallet_entries_business_unique") {
			slog.Info("agent commission settle already applied, skipping",
				"service_day", yesterday.Format("2006-01-02"))
			r.lastRun = yesterday
			return
		}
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
