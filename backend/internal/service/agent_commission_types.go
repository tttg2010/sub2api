package service

import (
	"context"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

// Agent commission subsystem (V1.2)
//
// 本模块承接「代理推荐客户→客户真实付费→代理按价差拿佣金」的流程。
// 与旧的 affiliate 返利（基于充值的比例返利）不共享数据，也不互转：
//   * 本模块以 agents + agent_bindings 单独记录归属；
//   * 客户只能同时持有一个代理归属，有归属时旧返利路径被 affiliateService 跳过；
//   * 佣金事件只在实际钱包扣款成功时写入，同事务保证不重复不丢单。
//
// 金额单位与现有 usage_billing 一致采用 NUMERIC(20,8)；折扣以基点存储，
// 1 bp = 0.01%，10000 bp = 100%。

const (
	AgentDiscountRateMax        = 10000 // 100%（10 折）
	AgentDiscountRateMin        = 0
	AgentIntentTTL              = 15 * time.Minute
	AgentCommissionCurrencyUSD  = "USD"
	AgentSettlementTimeZone     = "Asia/Shanghai"
)

// 代理生命周期
const (
	AgentStatusActive     = "active"
	AgentStatusPaused     = "paused"
	AgentStatusTerminated = "terminated"
)

// 报价状态
const (
	AgentOfferStatusActive  = "active"
	AgentOfferStatusRevoked = "revoked"
)

// 事件资格
const (
	CommissionEligibilityEligible = "eligible"
	CommissionEligibilityHeld     = "held"
	CommissionEligibilityExcluded = "excluded"
)

// 提现工单状态机。
//
//	待审核 → 待补件 → 待审核
//	待审核 → 暂缓 → 待审核
//	待审核 → 驳回
//	待审核 → 已撤回
//	待审核 → 批准待付 → 付款中 → 已支付
//	                     → 结果未知 → 已支付
//	                     → 确认未付（释放）
const (
	WithdrawalStatePending    = "待审核"
	WithdrawalStateNeedInfo   = "待补件"
	WithdrawalStateOnHold     = "暂缓"
	WithdrawalStateRejected   = "驳回"
	WithdrawalStateCanceled   = "已撤回"
	WithdrawalStateApproved   = "批准待付"
	WithdrawalStatePaying     = "付款中"
	WithdrawalStateUnknown    = "结果未知"
	WithdrawalStatePaid       = "已支付"
	WithdrawalStateFailed     = "确认未付"
)

// WithdrawalHoldStates 是占用可用余额的状态集合。进入这些状态时钱包的
// available_delta 为负、held_delta 为正；离开时镜像归还。
var WithdrawalHoldStates = map[string]struct{}{
	WithdrawalStateApproved: {},
	WithdrawalStatePaying:   {},
	WithdrawalStateUnknown:  {},
}

// WithdrawalTerminalStates 一旦进入就不再变化。
var WithdrawalTerminalStates = map[string]struct{}{
	WithdrawalStateRejected: {},
	WithdrawalStateCanceled: {},
	WithdrawalStatePaid:     {},
	WithdrawalStateFailed:   {},
}

// WithdrawalAllowedTransitions 严格控制状态机，前端与服务端同源。
var WithdrawalAllowedTransitions = map[string][]string{
	WithdrawalStatePending:  {WithdrawalStateApproved, WithdrawalStateNeedInfo, WithdrawalStateOnHold, WithdrawalStateRejected, WithdrawalStateCanceled},
	WithdrawalStateNeedInfo: {WithdrawalStatePending, WithdrawalStateRejected, WithdrawalStateCanceled},
	WithdrawalStateOnHold:   {WithdrawalStatePending, WithdrawalStateRejected, WithdrawalStateCanceled},
	WithdrawalStateApproved: {WithdrawalStatePaying, WithdrawalStateFailed},
	WithdrawalStatePaying:   {WithdrawalStatePaid, WithdrawalStateUnknown, WithdrawalStateFailed},
	WithdrawalStateUnknown:  {WithdrawalStatePaid, WithdrawalStateFailed},
}

// Agent 表示一个代理档案，是对外业务的最小主体。
type Agent struct {
	ID                 int64
	UserID             int64
	Name               string
	Status             string
	ContractVersion    string
	AllowMinRateBp     int
	AllowMaxRateBp     int
	DefaultSaleRateBp  int
	BaseRateBp         int // 从设置/合同里读取的代理结算底价
	Contact            string
	PayoutAccount      string
	PayoutVerified     bool
	Notes              string
	CreatedAt          time.Time
	UpdatedAt          time.Time
}

// AgentOffer 表示一份可邀请的报价方案。
type AgentOffer struct {
	ID         int64
	AgentID    int64
	Label      string
	SaleRateBp int
	BaseRateBp int
	Status     string
	MaxUses    int
	UsedCount  int
	ExpiresAt  *time.Time
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

// AgentBinding 客户到代理的归属。
type AgentBinding struct {
	ID              int64
	CustomerUserID  int64
	AgentID         int64
	OfferID         int64
	SaleRateBp      int
	BaseRateBp      int
	BoundAt         time.Time
	EndedAt         *time.Time
	Source          string
}

// CommissionEvent 一笔佣金计提或冲正。
type CommissionEvent struct {
	ID                int64
	AgentID           int64
	CustomerUserID    int64
	BindingID         *int64
	SourceKind        string // usage / reversal / adjustment
	SourceKey         string
	ServiceDay        time.Time
	Currency          string
	ListAmount        float64
	ChargedAmount     float64
	BaseAmount        float64
	Commission        float64
	SaleRateBp        int
	BaseRateBp        int
	Eligibility       string
	HoldReason        string
	PostedStatementID *int64
	CreatedAt         time.Time
}

// CommissionEventInput 由计费挂钩传入。
type CommissionEventInput struct {
	SourceKind    string
	SourceKey     string
	CustomerUserID int64
	Currency      string
	ListAmount    float64
	ChargedAmount float64
	Eligibility   string
	HoldReason    string
	ServiceDay    time.Time
}

// AgentWallet 读模型。
type AgentWallet struct {
	AgentID   int64
	Currency  string
	Available float64
	Held      float64
	Paid      float64
	UpdatedAt time.Time
}

// WithdrawalTicket 代表一笔客服登记的提现意向。
type WithdrawalTicket struct {
	ID          int64
	Ticket      string
	AgentID     int64
	Currency    string
	Amount      float64
	State       string
	ExternalRef string
	PayoutMemo  string
	CreatedBy   string
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// WithdrawalEvent 状态变更审计记录。
type WithdrawalEvent struct {
	ID           int64
	WithdrawalID int64
	FromState    string
	ToState      string
	Actor        string
	ActorRole    string
	Memo         string
	CreatedAt    time.Time
}

// AgentSignupIntent 由 ResolveInvite 产生的短期意向，注册时按 IntentKey 原子消费。
type AgentSignupIntent struct {
	IntentKey  string
	OfferID    int64
	AgentID    int64
	SaleRateBp int
	BaseRateBp int
	ExpiresAt  time.Time
}

// AgentCustomerSummary 代理视角的客户聚合。
type AgentCustomerSummary struct {
	CustomerUserID int64
	MaskedEmail    string
	OfferLabel     string
	BoundAt        time.Time
	SaleRateBp     int
	ChargedTotal   float64
	CommissionTotal float64
}

// AgentStatementSummary 日结汇总。
type AgentStatementSummary struct {
	ID              int64
	AgentID         int64
	ServiceDay      time.Time
	Currency        string
	Revision        int
	EventCount      int
	GrossCharged    float64
	BaseTotal       float64
	CommissionTotal float64
	AdjustmentTotal float64
	NetTotal        float64
	Status          string
	PostedAt        time.Time
}

// Errors
var (
	ErrAgentNotFound          = infraerrors.NotFound("AGENT_NOT_FOUND", "agent not found")
	ErrAgentDisabled          = infraerrors.BadRequest("AGENT_INACTIVE", "agent is not active")
	ErrAgentDuplicateUser     = infraerrors.Conflict("AGENT_DUPLICATE_USER", "user is already an agent")
	ErrAgentOfferNotFound     = infraerrors.NotFound("AGENT_OFFER_NOT_FOUND", "offer not found")
	ErrAgentOfferRevoked      = infraerrors.BadRequest("AGENT_OFFER_REVOKED", "offer is revoked")
	ErrAgentOfferExpired      = infraerrors.BadRequest("AGENT_OFFER_EXPIRED", "offer expired")
	ErrAgentOfferExhausted    = infraerrors.BadRequest("AGENT_OFFER_EXHAUSTED", "offer usage limit reached")
	ErrAgentRateOutOfRange    = infraerrors.BadRequest("AGENT_RATE_OUT_OF_RANGE", "sale rate out of allowed range")
	ErrAgentIntentInvalid     = infraerrors.BadRequest("AGENT_INTENT_INVALID", "signup intent invalid or expired")
	ErrAgentBindingExists     = infraerrors.Conflict("AGENT_BINDING_EXISTS", "customer already bound to an agent")
	ErrAgentFeatureDisabled   = infraerrors.BadRequest("AGENT_FEATURE_DISABLED", "agent feature is disabled")
	ErrWithdrawalNotFound     = infraerrors.NotFound("WITHDRAWAL_NOT_FOUND", "withdrawal ticket not found")
	ErrWithdrawalTicketTaken  = infraerrors.Conflict("WITHDRAWAL_TICKET_TAKEN", "withdrawal ticket already exists")
	ErrWithdrawalStateInvalid = infraerrors.BadRequest("WITHDRAWAL_STATE_INVALID", "invalid state transition")
	ErrWithdrawalNoBalance    = infraerrors.BadRequest("WITHDRAWAL_NO_BALANCE", "available balance insufficient")
	ErrWithdrawalDuplicateRef = infraerrors.Conflict("WITHDRAWAL_DUPLICATE_REF", "external reference already used")
	ErrAgentSupportMissing    = infraerrors.BadRequest("AGENT_SUPPORT_MISSING", "support WeChat contact not configured")
	ErrAgentBindingNotFound   = infraerrors.NotFound("AGENT_BINDING_NOT_FOUND", "agent binding not found")
)

// AgentCommissionRepository 定义仓储层能力，由 Postgres 实现；单测用内存桩实现。
type AgentCommissionRepository interface {
	// Agents / Offers / Bindings
	CreateAgent(ctx context.Context, a *Agent) (*Agent, error)
	UpdateAgent(ctx context.Context, a *Agent) (*Agent, error)
	GetAgent(ctx context.Context, id int64) (*Agent, error)
	GetAgentByUserID(ctx context.Context, userID int64) (*Agent, error)
	ListAgents(ctx context.Context, status string, page, pageSize int) ([]*Agent, int, error)

	CreateOffer(ctx context.Context, o *AgentOffer, tokenHash string) (*AgentOffer, error)
	RevokeOffer(ctx context.Context, agentID, offerID int64) error
	GetOfferByTokenHash(ctx context.Context, tokenHash string) (*AgentOffer, error)
	ListOffers(ctx context.Context, agentID int64) ([]*AgentOffer, error)

	// 保存注册意向，原子性地占一个 use
	CreateSignupIntent(ctx context.Context, intent *AgentSignupIntent, offerID int64) error
	ConsumeSignupIntent(ctx context.Context, intentKey string, customerUserID int64) (*AgentSignupIntent, error)

	CreateBinding(ctx context.Context, b *AgentBinding) (*AgentBinding, error)
	GetBindingByCustomer(ctx context.Context, customerUserID int64) (*AgentBinding, error)

	// 佣金事件 & 日结 & 钱包
	InsertCommissionEvent(ctx context.Context, ev *CommissionEvent) (bool, error) // 返回 inserted=false 表示 SourceKey 已存在
	ListPendingEvents(ctx context.Context, serviceDay time.Time) ([]*CommissionEvent, error)
	MarkEventsPosted(ctx context.Context, statementID int64, eventIDs []int64) error
	CreateStatement(ctx context.Context, s *AgentStatementSummary, walletEntryBusinessKey string, memo string) (*AgentStatementSummary, error)
	ListStatementsByAgent(ctx context.Context, agentID int64, page, pageSize int) ([]*AgentStatementSummary, int, error)
	// NextStatementRevision 返回同 (agent, day, currency) 的下一个可用 revision；
	// 没有历史记录时返回 1，有记录时返回 max+1。
	NextStatementRevision(ctx context.Context, agentID int64, serviceDay time.Time, currency string) (int, error)

	// 钱包：原子性累加，金额由调用方算好
	ApplyWalletMutation(ctx context.Context, m WalletMutation) (*AgentWallet, error)
	GetWallet(ctx context.Context, agentID int64, currency string) (*AgentWallet, error)

	// 提现工单
	CreateWithdrawal(ctx context.Context, w *WithdrawalTicket) (*WithdrawalTicket, error)
	GetWithdrawal(ctx context.Context, id int64) (*WithdrawalTicket, error)
	GetWithdrawalByTicket(ctx context.Context, ticket string) (*WithdrawalTicket, error)
	ListWithdrawals(ctx context.Context, filter WithdrawalFilter) ([]*WithdrawalTicket, int, error)
	TransitionWithdrawal(ctx context.Context, cmd WithdrawalTransitionCmd) (*WithdrawalTicket, error)
	ListWithdrawalEvents(ctx context.Context, withdrawalID int64) ([]*WithdrawalEvent, error)

	// 代理视图
	ListAgentCustomers(ctx context.Context, agentID int64, page, pageSize int) ([]*AgentCustomerSummary, int, error)
}

// WalletMutation 描述一次钱包流水和聚合变更。available_delta/held_delta/paid_delta
// 由调用方根据业务含义填写。Repository 负责在同一事务里更新 agent_wallet_entries
// 和 agent_wallet_balances。
type WalletMutation struct {
	AgentID        int64
	Currency       string
	EntryType      string
	BusinessKey    string
	ReferenceID    *int64
	AvailableDelta float64
	HeldDelta      float64
	PaidDelta      float64
	Memo           string
}

// WithdrawalFilter 管理端筛选参数。
type WithdrawalFilter struct {
	AgentID  int64
	State    string
	Page     int
	PageSize int
}

// WithdrawalTransitionCmd 描述一次状态推进。
type WithdrawalTransitionCmd struct {
	WithdrawalID int64
	FromState    string
	ToState      string
	Actor        string
	ActorRole    string
	Memo         string
	ExternalRef  string
}
