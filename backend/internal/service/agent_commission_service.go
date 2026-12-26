package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/shopspring/decimal"
)

// AgentCommissionService 承担代理商与佣金的全部业务规则。
// 任何写操作都要求满足以下三条：
//  1. 幂等性由数据库唯一键落实；
//  2. 金额使用 decimal 定点运算，与现有计费的 NUMERIC(20,8) 对齐；
//  3. 状态跃迁必须经由 WithdrawalAllowedTransitions 校验，不允许直接写库跳过。
type AgentCommissionService struct {
	repo           AgentCommissionRepository
	settingService AgentCommissionSettings
	clock          func() time.Time
}

// AgentCommissionSettings 抽象配置依赖，便于测试与解耦。
// 实际由 *SettingService 实现。
type AgentCommissionSettings interface {
	IsAgentCommissionEnabled(ctx context.Context) bool
	GetAgentDefaultBaseRateBp(ctx context.Context) int
	GetAgentSupportWeChat(ctx context.Context) AgentSupportContact
}

// AgentSupportContact 配置客服微信联系方式。
type AgentSupportContact struct {
	Handle string // 微信号或公众号
	QRURL  string // 二维码图片 URL
	Note   string // 展示说明
}

// NewAgentCommissionService 组装服务。
func NewAgentCommissionService(repo AgentCommissionRepository, settings AgentCommissionSettings) *AgentCommissionService {
	return &AgentCommissionService{repo: repo, settingService: settings, clock: time.Now}
}

// SetClock 仅供测试覆盖业务时钟。
func (s *AgentCommissionService) SetClock(fn func() time.Time) {
	if fn == nil {
		return
	}
	s.clock = fn
}

func (s *AgentCommissionService) now() time.Time {
	if s == nil || s.clock == nil {
		return time.Now()
	}
	return s.clock()
}

// IsEnabled 对外暴露开关状态，网关层据此决定是否尝试命中归属。
func (s *AgentCommissionService) IsEnabled(ctx context.Context) bool {
	if s == nil || s.settingService == nil {
		return false
	}
	return s.settingService.IsAgentCommissionEnabled(ctx)
}

// ============================= 代理档案 =============================

// CreateAgentInput 管理员建立代理档案的输入。
type CreateAgentInput struct {
	UserID            int64
	Name              string
	ContractVersion   string
	AllowMinRateBp    int
	AllowMaxRateBp    int
	DefaultSaleRateBp int
	Contact           string
	Notes             string
}

// CreateAgent 校验并写入档案。重复开通返回 ErrAgentDuplicateUser。
func (s *AgentCommissionService) CreateAgent(ctx context.Context, in CreateAgentInput) (*Agent, error) {
	if s == nil {
		return nil, ErrAgentFeatureDisabled
	}
	if in.UserID <= 0 || strings.TrimSpace(in.Name) == "" {
		return nil, infraerrors.BadRequest("AGENT_INPUT_INVALID", "user_id and name are required")
	}
	if err := validateRateBounds(in.AllowMinRateBp, in.AllowMaxRateBp, in.DefaultSaleRateBp); err != nil {
		return nil, err
	}
	a := &Agent{
		UserID:            in.UserID,
		Name:              strings.TrimSpace(in.Name),
		Status:            AgentStatusActive,
		ContractVersion:   agentFirstNonEmpty(in.ContractVersion, "v1"),
		AllowMinRateBp:    in.AllowMinRateBp,
		AllowMaxRateBp:    in.AllowMaxRateBp,
		DefaultSaleRateBp: in.DefaultSaleRateBp,
		Contact:           strings.TrimSpace(in.Contact),
		Notes:             strings.TrimSpace(in.Notes),
	}
	created, err := s.repo.CreateAgent(ctx, a)
	if err != nil {
		return nil, err
	}
	return created, nil
}

// UpdateAgentStatusInput 控制代理暂停或终止。
type UpdateAgentStatusInput struct {
	AgentID int64
	Status  string
}

// UpdateAgentStatus 暂停/恢复/终止；暂停后仅阻止新注册，不影响既有客户合同。
func (s *AgentCommissionService) UpdateAgentStatus(ctx context.Context, in UpdateAgentStatusInput) (*Agent, error) {
	switch in.Status {
	case AgentStatusActive, AgentStatusPaused, AgentStatusTerminated:
	default:
		return nil, infraerrors.BadRequest("AGENT_STATUS_INVALID", "invalid status")
	}
	a, err := s.repo.GetAgent(ctx, in.AgentID)
	if err != nil {
		return nil, err
	}
	if a.Status == AgentStatusTerminated {
		return nil, infraerrors.BadRequest("AGENT_TERMINATED", "terminated agent cannot change status")
	}
	a.Status = in.Status
	return s.repo.UpdateAgent(ctx, a)
}

// UpdateAgentProfileInput 管理员修改代理档案的可变字段。零值字段表示不改。
// 折扣区间以基点传递，和 CreateAgent 保持一致：3000 = 3 折。
// 强约束：
//   - 0 < AllowMinRateBp ≤ DefaultSaleRateBp ≤ AllowMaxRateBp ≤ 10000
//   - AllowMinRateBp 必须 ≥ 平台结算底价 (settings.agent_default_base_rate_bp)，
//     否则代理报价无利润空间
//
// 兼容只传部分字段的 PATCH 语义：nil 或 0 视为「不改」。
type UpdateAgentProfileInput struct {
	AgentID           int64
	Name              *string
	AllowMinRateBp    *int
	AllowMaxRateBp    *int
	DefaultSaleRateBp *int
	Contact           *string
	Notes             *string
	ContractVersion   *string
	PayoutAccount     *string
}

// UpdateAgentProfile 修改代理档案。
// 终止态代理拒绝修改，避免审计上代理"死后复生"。
func (s *AgentCommissionService) UpdateAgentProfile(ctx context.Context, in UpdateAgentProfileInput) (*Agent, error) {
	if in.AgentID <= 0 {
		return nil, infraerrors.BadRequest("AGENT_ID_REQUIRED", "agent id is required")
	}
	a, err := s.repo.GetAgent(ctx, in.AgentID)
	if err != nil {
		return nil, err
	}
	if a.Status == AgentStatusTerminated {
		return nil, infraerrors.BadRequest("AGENT_TERMINATED", "terminated agent cannot be edited")
	}

	// 按 PATCH 语义合并字段
	if in.Name != nil {
		name := strings.TrimSpace(*in.Name)
		if name == "" {
			return nil, infraerrors.BadRequest("AGENT_NAME_REQUIRED", "name is required")
		}
		a.Name = name
	}
	if in.AllowMinRateBp != nil {
		a.AllowMinRateBp = *in.AllowMinRateBp
	}
	if in.AllowMaxRateBp != nil {
		a.AllowMaxRateBp = *in.AllowMaxRateBp
	}
	if in.DefaultSaleRateBp != nil {
		a.DefaultSaleRateBp = *in.DefaultSaleRateBp
	}
	if in.Contact != nil {
		a.Contact = strings.TrimSpace(*in.Contact)
	}
	if in.Notes != nil {
		a.Notes = strings.TrimSpace(*in.Notes)
	}
	if in.ContractVersion != nil {
		a.ContractVersion = strings.TrimSpace(*in.ContractVersion)
	}
	if in.PayoutAccount != nil {
		a.PayoutAccount = strings.TrimSpace(*in.PayoutAccount)
	}

	// 自洽校验：min ≤ default ≤ max，全部落在 (0, 10000]。
	if a.AllowMinRateBp <= 0 || a.AllowMinRateBp > 10000 ||
		a.AllowMaxRateBp <= 0 || a.AllowMaxRateBp > 10000 ||
		a.AllowMinRateBp > a.AllowMaxRateBp {
		return nil, ErrAgentRateOutOfRange
	}
	if a.DefaultSaleRateBp < a.AllowMinRateBp || a.DefaultSaleRateBp > a.AllowMaxRateBp {
		return nil, ErrAgentRateOutOfRange
	}

	// 平台结算底价下限：代理报价必须留出利润，且不得低于设置里的底价。
	baseRate := s.settingService.GetAgentDefaultBaseRateBp(ctx)
	if a.AllowMinRateBp < baseRate {
		return nil, ErrAgentRateOutOfRange
	}

	updated, err := s.repo.UpdateAgent(ctx, a)
	if err != nil {
		return nil, err
	}
	updated.BaseRateBp = baseRate
	return updated, nil
}

// GetAgent 读取代理档案；会把设置里的默认底价合并进来。
func (s *AgentCommissionService) GetAgent(ctx context.Context, id int64) (*Agent, error) {
	a, err := s.repo.GetAgent(ctx, id)
	if err != nil {
		return nil, err
	}
	a.BaseRateBp = s.settingService.GetAgentDefaultBaseRateBp(ctx)
	return a, nil
}

// GetAgentByUserID 便于登录态代理查档案。
func (s *AgentCommissionService) GetAgentByUserID(ctx context.Context, userID int64) (*Agent, error) {
	a, err := s.repo.GetAgentByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}
	a.BaseRateBp = s.settingService.GetAgentDefaultBaseRateBp(ctx)
	return a, nil
}

// ListAgents 分页列出代理。
func (s *AgentCommissionService) ListAgents(ctx context.Context, status string, page, pageSize int) ([]*Agent, int, error) {
	return s.repo.ListAgents(ctx, status, page, pageSize)
}

// ============================= 报价 =============================

// CreateOfferInput 创建报价。
type CreateOfferInput struct {
	AgentID    int64
	Label      string
	SaleRateBp int
	MaxUses    int
	ExpiresAt  *time.Time
}

// CreateOfferResult 带着一次性 token（原始值仅返回一次）。
type CreateOfferResult struct {
	Offer       *AgentOffer `json:"offer"`
	Token       string      `json:"token"`
	AffiliateCode string    `json:"affiliate_code,omitempty"`
}

// CreateOffer 代理或管理员新建报价方案。
func (s *AgentCommissionService) CreateOffer(ctx context.Context, in CreateOfferInput) (*CreateOfferResult, error) {
	a, err := s.GetAgent(ctx, in.AgentID)
	if err != nil {
		return nil, err
	}
	if a.Status != AgentStatusActive {
		return nil, ErrAgentDisabled
	}
	if in.SaleRateBp < a.AllowMinRateBp || in.SaleRateBp > a.AllowMaxRateBp {
		return nil, ErrAgentRateOutOfRange
	}
	baseRate := s.settingService.GetAgentDefaultBaseRateBp(ctx)
	if in.SaleRateBp < baseRate {
		return nil, ErrAgentRateOutOfRange
	}
	if strings.TrimSpace(in.Label) == "" {
		return nil, infraerrors.BadRequest("AGENT_OFFER_LABEL_REQUIRED", "label is required")
	}
	if in.MaxUses < 0 {
		return nil, infraerrors.BadRequest("AGENT_OFFER_MAX_USES_INVALID", "max_uses must be >= 0")
	}
	token, hash, err := newInviteToken()
	if err != nil {
		return nil, err
	}
	offer := &AgentOffer{
		AgentID:    in.AgentID,
		Label:      strings.TrimSpace(in.Label),
		SaleRateBp: in.SaleRateBp,
		BaseRateBp: baseRate,
		Status:     AgentOfferStatusActive,
		MaxUses:    in.MaxUses,
		ExpiresAt:  in.ExpiresAt,
	}
	created, err := s.repo.CreateOffer(ctx, offer, hash)
	if err != nil {
		return nil, err
	}
	return &CreateOfferResult{Offer: created, Token: token}, nil
}

// RevokeOffer 代理或管理员撤销报价。已绑定客户不受影响。
func (s *AgentCommissionService) RevokeOffer(ctx context.Context, agentID, offerID int64) error {
	return s.repo.RevokeOffer(ctx, agentID, offerID)
}

// ListOffers 列出某代理的全部报价。
func (s *AgentCommissionService) ListOffers(ctx context.Context, agentID int64) ([]*AgentOffer, error) {
	return s.repo.ListOffers(ctx, agentID)
}

// ============================= 邀请链接解析与消费 =============================

// ResolveInviteResult 返回受邀注册页所需信息及短期意向 key。
type ResolveInviteResult struct {
	AgentName  string
	OfferLabel string
	SaleRateBp int
	BaseRateBp int
	IntentKey  string
	ExpiresAt  time.Time
}

// ResolveInvite 解析令牌并建立短期注册意向。
func (s *AgentCommissionService) ResolveInvite(ctx context.Context, token string) (*ResolveInviteResult, error) {
	if !s.IsEnabled(ctx) {
		return nil, ErrAgentFeatureDisabled
	}
	hash := hashInviteToken(token)
	offer, err := s.repo.GetOfferByTokenHash(ctx, hash)
	if err != nil {
		return nil, err
	}
	if offer.Status != AgentOfferStatusActive {
		return nil, ErrAgentOfferRevoked
	}
	if offer.ExpiresAt != nil && offer.ExpiresAt.Before(s.now()) {
		return nil, ErrAgentOfferExpired
	}
	if offer.MaxUses > 0 && offer.UsedCount >= offer.MaxUses {
		return nil, ErrAgentOfferExhausted
	}
	agent, err := s.repo.GetAgent(ctx, offer.AgentID)
	if err != nil {
		return nil, err
	}
	if agent.Status != AgentStatusActive {
		return nil, ErrAgentDisabled
	}
	intent := &AgentSignupIntent{
		IntentKey:  agentRandomHex(32),
		OfferID:    offer.ID,
		AgentID:    offer.AgentID,
		SaleRateBp: offer.SaleRateBp,
		BaseRateBp: offer.BaseRateBp,
		ExpiresAt:  s.now().Add(AgentIntentTTL),
	}
	if err := s.repo.CreateSignupIntent(ctx, intent, offer.ID); err != nil {
		return nil, err
	}
	return &ResolveInviteResult{
		AgentName:  agent.Name,
		OfferLabel: offer.Label,
		SaleRateBp: offer.SaleRateBp,
		BaseRateBp: offer.BaseRateBp,
		IntentKey:  intent.IntentKey,
		ExpiresAt:  intent.ExpiresAt,
	}, nil
}

// ConsumeIntent 注册流程原子消费意向并建立绑定。必须在注册事务外或事务结尾调用；
// 若此前客户已经绑定过其他代理，会返回 ErrAgentBindingExists，调用方可以选择
// 把注册仍视为成功、但归属按旧状态处理。
func (s *AgentCommissionService) ConsumeIntent(ctx context.Context, intentKey string, customerUserID int64) (*AgentBinding, error) {
	if intentKey == "" || customerUserID <= 0 {
		return nil, ErrAgentIntentInvalid
	}
	if !s.IsEnabled(ctx) {
		return nil, ErrAgentFeatureDisabled
	}
	intent, err := s.repo.ConsumeSignupIntent(ctx, intentKey, customerUserID)
	if err != nil {
		return nil, err
	}
	if intent.ExpiresAt.Before(s.now()) {
		return nil, ErrAgentIntentInvalid
	}
	binding := &AgentBinding{
		CustomerUserID: customerUserID,
		AgentID:        intent.AgentID,
		OfferID:        intent.OfferID,
		SaleRateBp:     intent.SaleRateBp,
		BaseRateBp:     intent.BaseRateBp,
		Source:         "register",
		BoundAt:        s.now(),
	}
	return s.repo.CreateBinding(ctx, binding)
}

// GetBinding 返回客户当前归属（nil, nil 表示未绑定代理）。
func (s *AgentCommissionService) GetBinding(ctx context.Context, customerUserID int64) (*AgentBinding, error) {
	b, err := s.repo.GetBindingByCustomer(ctx, customerUserID)
	if err != nil {
		if infraerrors.Reason(err) == "AGENT_BINDING_NOT_FOUND" {
			return nil, nil
		}
		return nil, err
	}
	return b, nil
}

// ============================= 佣金事件 =============================

// RecordCommission 由计费挂钩调用。SourceKey 必须唯一且与扣费事件一一对应。
// 返回 inserted=false 表示事件已记录过，调用方应当视为幂等成功。
func (s *AgentCommissionService) RecordCommission(ctx context.Context, in CommissionEventInput) (bool, error) {
	if !s.IsEnabled(ctx) {
		return false, nil
	}
	binding := in.BindingSnapshot
	if binding == nil {
		var err error
		binding, err = s.GetBinding(ctx, in.CustomerUserID)
		if err != nil {
			return false, err
		}
	}
	if binding == nil || binding.EndedAt != nil {
		return false, nil
	}
	if binding.CustomerUserID != in.CustomerUserID {
		return false, ErrAgentBindingNotFound
	}
	currency := agentFirstNonEmpty(in.Currency, AgentCommissionCurrencyUSD)
	listAmount := QuantizeUsageBillingAmount(in.ListAmount)
	chargedAmount := QuantizeUsageBillingAmount(in.ChargedAmount)
	eligibility := in.Eligibility
	if eligibility == "" {
		eligibility = CommissionEligibilityEligible
	}
	// base = charged * base/sale（口径一致，先按客户实扣拆分）
	//      更严格：base = list * base_rate；这里采用后者以符合方案 §02：
	baseAmount := decimal.NewFromFloat(listAmount).
		Mul(decimal.NewFromInt(int64(binding.BaseRateBp))).
		Div(decimal.NewFromInt(10000)).
		Round(8).
		InexactFloat64()
	var commission float64
	if eligibility == CommissionEligibilityEligible {
		commission = decimal.NewFromFloat(chargedAmount).
			Sub(decimal.NewFromFloat(baseAmount)).
			Round(8).
			InexactFloat64()
		if commission < 0 {
			commission = 0
		}
	}
	if math.IsNaN(commission) || math.IsInf(commission, 0) {
		return false, infraerrors.BadRequest("COMMISSION_NON_FINITE", "non-finite commission")
	}
	serviceDay := in.ServiceDay
	if serviceDay.IsZero() {
		serviceDay = startOfDayInShanghai(s.now())
	}
	ev := &CommissionEvent{
		AgentID:        binding.AgentID,
		CustomerUserID: in.CustomerUserID,
		BindingID:      &binding.ID,
		SourceKind:     agentFirstNonEmpty(in.SourceKind, "usage"),
		SourceKey:      in.SourceKey,
		ServiceDay:     serviceDay,
		Currency:       currency,
		ListAmount:     listAmount,
		ChargedAmount:  chargedAmount,
		BaseAmount:     baseAmount,
		Commission:     commission,
		SaleRateBp:     binding.SaleRateBp,
		BaseRateBp:     binding.BaseRateBp,
		Eligibility:    eligibility,
		HoldReason:     in.HoldReason,
	}
	return s.repo.InsertCommissionEvent(ctx, ev)
}

// ============================= 日结 =============================

// Settle 对指定业务日的全部待入账事件进行日结。幂等：重复执行不会重复入账。
// 返回处理的日账数量。
func (s *AgentCommissionService) Settle(ctx context.Context, serviceDay time.Time) (int, error) {
	if !s.IsEnabled(ctx) {
		return 0, nil
	}
	posted := 0
	err := s.repo.WithSettlement(ctx, serviceDay, func(repo AgentSettlementRepository) error {
		var err error
		posted, err = s.settleOnRepository(ctx, serviceDay, repo)
		return err
	})
	if err != nil {
		return 0, err // Do not report success when the transaction/commit failed.
	}
	return posted, nil
}

func (s *AgentCommissionService) settleOnRepository(ctx context.Context, serviceDay time.Time, repo AgentSettlementRepository) (int, error) {
	events, err := repo.ListPendingEvents(ctx, serviceDay)
	if err != nil {
		return 0, err
	}
	if len(events) == 0 {
		return 0, nil
	}
	groups := map[int64]map[string][]*CommissionEvent{}
	for _, ev := range events {
		if ev.Eligibility != CommissionEligibilityEligible {
			continue
		}
		if _, ok := groups[ev.AgentID]; !ok {
			groups[ev.AgentID] = map[string][]*CommissionEvent{}
		}
		groups[ev.AgentID][ev.Currency] = append(groups[ev.AgentID][ev.Currency], ev)
	}
	posted := 0
	for agentID, byCurrency := range groups {
		for currency, evs := range byCurrency {
			var totalCharged, totalBase, totalCommission, totalAdjustment decimal.Decimal
			eventIDs := make([]int64, 0, len(evs))
			for _, ev := range evs {
				eventIDs = append(eventIDs, ev.ID)
				totalCharged = totalCharged.Add(decimal.NewFromFloat(ev.ChargedAmount))
				totalBase = totalBase.Add(decimal.NewFromFloat(ev.BaseAmount))
				if ev.SourceKind == "reversal" || ev.SourceKind == "adjustment" {
					totalAdjustment = totalAdjustment.Add(decimal.NewFromFloat(ev.Commission))
				} else {
					totalCommission = totalCommission.Add(decimal.NewFromFloat(ev.Commission))
				}
			}
			net := totalCommission.Add(totalAdjustment).Round(8).InexactFloat64()
			if net <= 0 {
				continue
			}
			revision, err := repo.NextStatementRevision(ctx, agentID, serviceDay, currency)
			if err != nil {
				return posted, err
			}
			statement := &AgentStatementSummary{
				AgentID:         agentID,
				ServiceDay:      serviceDay,
				Currency:        currency,
				Revision:        revision,
				EventCount:      len(evs),
				GrossCharged:    totalCharged.Round(8).InexactFloat64(),
				BaseTotal:       totalBase.Round(8).InexactFloat64(),
				CommissionTotal: totalCommission.Round(8).InexactFloat64(),
				AdjustmentTotal: totalAdjustment.Round(8).InexactFloat64(),
				NetTotal:        net,
				Status:          "posted",
				PostedAt:        s.now(),
			}
			// business_key 带 revision，补结不会与初次结算冲突。
			businessKey := fmt.Sprintf("accrual:%d:%s:%d", agentID, serviceDay.Format("2006-01-02"), revision)
			memoSuffix := ""
			if revision > 1 {
				memoSuffix = fmt.Sprintf("（补结 v%d）", revision)
			}
			memo := fmt.Sprintf("T+1 日结 %s 共 %d 笔%s", serviceDay.Format("2006-01-02"), len(evs), memoSuffix)
			created, err := repo.CreateStatement(ctx, statement, businessKey, memo)
			if err != nil {
				return posted, err
			}
			if err := repo.MarkEventsPosted(ctx, created.ID, eventIDs); err != nil {
				return posted, err
			}
			posted++
		}
	}
	return posted, nil
}

// ============================= 钱包 =============================

// GetWallet 读聚合余额，缺省返回 0。
func (s *AgentCommissionService) GetWallet(ctx context.Context, agentID int64, currency string) (*AgentWallet, error) {
	w, err := s.repo.GetWallet(ctx, agentID, agentFirstNonEmpty(currency, AgentCommissionCurrencyUSD))
	if err != nil {
		return nil, err
	}
	return w, nil
}

// ============================= 提现（客服微信受理） =============================

// SupportContact 返回当前客服微信配置；用于代理端弹窗展示。
func (s *AgentCommissionService) SupportContact(ctx context.Context) AgentSupportContact {
	if s == nil || s.settingService == nil {
		return AgentSupportContact{}
	}
	return s.settingService.GetAgentSupportWeChat(ctx)
}

// RegisterWithdrawalInput 由客服内部登记。
type RegisterWithdrawalInput struct {
	Ticket    string
	AgentID   int64
	Currency  string
	Amount    float64
	CreatedBy string
	Memo      string
}

// RegisterWithdrawal 新建一笔待审核工单，不占用余额。
func (s *AgentCommissionService) RegisterWithdrawal(ctx context.Context, in RegisterWithdrawalInput) (*WithdrawalTicket, error) {
	ticket := strings.TrimSpace(strings.ToUpper(in.Ticket))
	if !isValidWithdrawalTicket(ticket) {
		return nil, infraerrors.BadRequest("WITHDRAWAL_TICKET_INVALID", "ticket must match ^[A-Z0-9-]{2,28}$")
	}
	amount := QuantizeUsageBillingAmount(in.Amount)
	if amount <= 0 {
		return nil, infraerrors.BadRequest("WITHDRAWAL_AMOUNT_INVALID", "amount must be positive")
	}
	currency := agentFirstNonEmpty(in.Currency, AgentCommissionCurrencyUSD)
	// 可用余额检查（用户友好；真正占用在 approve 时再原子校验一次）
	wallet, err := s.repo.GetWallet(ctx, in.AgentID, currency)
	if err != nil {
		return nil, err
	}
	if amount > wallet.Available {
		return nil, ErrWithdrawalNoBalance
	}
	w := &WithdrawalTicket{
		Ticket:     ticket,
		AgentID:    in.AgentID,
		Currency:   currency,
		Amount:     amount,
		State:      WithdrawalStatePending,
		CreatedBy:  strings.TrimSpace(in.CreatedBy),
		PayoutMemo: strings.TrimSpace(in.Memo),
	}
	return s.repo.CreateWithdrawal(ctx, w)
}

// TransitionWithdrawalInput 推进工单状态。
type TransitionWithdrawalInput struct {
	WithdrawalID int64
	ToState      string
	Actor        string
	ActorRole    string
	Memo         string
	ExternalRef  string
}

// TransitionWithdrawal 状态机入口。审批通过/付款成功等会触发钱包占用或核销。
func (s *AgentCommissionService) TransitionWithdrawal(ctx context.Context, in TransitionWithdrawalInput) (*WithdrawalTicket, error) {
	w, err := s.repo.GetWithdrawal(ctx, in.WithdrawalID)
	if err != nil {
		return nil, err
	}
	if _, ok := WithdrawalTerminalStates[w.State]; ok {
		return nil, ErrWithdrawalStateInvalid
	}
	allowed, ok := WithdrawalAllowedTransitions[w.State]
	if !ok || !containsString(allowed, in.ToState) {
		return nil, ErrWithdrawalStateInvalid
	}
	if in.ToState == WithdrawalStatePaid {
		ref := strings.TrimSpace(strings.ToUpper(in.ExternalRef))
		if ref == "" {
			return nil, infraerrors.BadRequest("WITHDRAWAL_REF_REQUIRED", "external reference required for paid")
		}
		w.ExternalRef = ref
	}
	cmd := WithdrawalTransitionCmd{
		WithdrawalID: in.WithdrawalID,
		FromState:    w.State,
		ToState:      in.ToState,
		Actor:        in.Actor,
		ActorRole:    in.ActorRole,
		Memo:         in.Memo,
		ExternalRef:  w.ExternalRef,
	}
	return s.repo.TransitionWithdrawal(ctx, cmd)
}

// ListWithdrawals 管理端查询。
func (s *AgentCommissionService) ListWithdrawals(ctx context.Context, filter WithdrawalFilter) ([]*WithdrawalTicket, int, error) {
	return s.repo.ListWithdrawals(ctx, filter)
}

// ListWithdrawalEvents 查看工单流水。
func (s *AgentCommissionService) ListWithdrawalEvents(ctx context.Context, withdrawalID int64) ([]*WithdrawalEvent, error) {
	return s.repo.ListWithdrawalEvents(ctx, withdrawalID)
}

// ListAgentCustomers 代理端查看客户聚合数据。
func (s *AgentCommissionService) ListAgentCustomers(ctx context.Context, agentID int64, page, pageSize int) ([]*AgentCustomerSummary, int, error) {
	a, err := s.GetAgent(ctx, agentID)
	if err != nil {
		return nil, 0, err
	}
	items, total, err := s.repo.ListAgentCustomers(ctx, agentID, page, pageSize)
	if err != nil {
		return nil, 0, err
	}
	for _, item := range items {
		item.EffectiveMinRateBp, item.EffectiveMaxRateBp = AgentCustomerRateBounds(a, a.BaseRateBp, item.BaseRateBp)
		item.CanEditRate = a.Status == AgentStatusActive && item.Source == "register" && item.EndedAt == nil && item.EffectiveMinRateBp <= item.EffectiveMaxRateBp
	}
	return items, total, nil
}

func (s *AgentCommissionService) UpdateCustomerRate(ctx context.Context, in UpdateAgentCustomerRateInput) (*AgentCustomerRateResult, error) {
	if !s.IsEnabled(ctx) {
		return nil, ErrAgentFeatureDisabled
	}
	if in.ActorUserID <= 0 || in.CustomerUserID <= 0 {
		return nil, infraerrors.BadRequest("AGENT_INPUT_INVALID", "authenticated user and customer are required")
	}
	if in.SaleRateBp <= 0 || in.SaleRateBp > AgentDiscountRateMax || in.ExpectedSaleRateBp < 0 {
		return nil, ErrAgentRateOutOfRange
	}
	return s.repo.UpdateCustomerRate(ctx, in)
}

// AgentCustomerRateBounds is shared by the display and transactional validation.
// A binding's contracted settlement base is immutable even if the global base falls.
func AgentCustomerRateBounds(a *Agent, globalBase, bindingBase int) (int, int) {
	return max(max(1, a.AllowMinRateBp), max(globalBase, bindingBase)), min(AgentDiscountRateMax, a.AllowMaxRateBp)
}

// ValidateAgentCustomerRate must be called with locked, current database records.
func ValidateAgentCustomerRate(a *Agent, b *AgentBinding, globalBase int, in UpdateAgentCustomerRateInput) error {
	if a.UserID != in.ActorUserID || b == nil || b.AgentID != a.ID || b.CustomerUserID != in.CustomerUserID {
		return ErrAgentBindingNotFound
	}
	if a.Status != AgentStatusActive {
		return ErrAgentDisabled
	}
	if b.EndedAt != nil || b.Source != "register" {
		return ErrAgentCustomerNotEditable
	}
	if b.SaleRateBp != in.ExpectedSaleRateBp {
		return ErrAgentRateConflict
	}
	lo, hi := AgentCustomerRateBounds(a, globalBase, b.BaseRateBp)
	if in.SaleRateBp < lo || in.SaleRateBp > hi {
		return ErrAgentRateOutOfRange
	}
	return nil
}

// ListStatements 代理或管理端查日账。
func (s *AgentCommissionService) ListStatements(ctx context.Context, agentID int64, page, pageSize int) ([]*AgentStatementSummary, int, error) {
	return s.repo.ListStatementsByAgent(ctx, agentID, page, pageSize)
}

// RecentCommissionWindow 代理工作台近 N 分钟实时佣金汇总。
// 用于弥补 T+1 日结的信息延迟：代理消费后几秒内就能在这里看到待入账佣金。
type RecentCommissionWindow struct {
	WindowMinutes      int                `json:"window_minutes"`
	WindowStartAt      time.Time          `json:"window_start_at"`
	WindowEndAt        time.Time          `json:"window_end_at"`
	Events             []*CommissionEvent `json:"events"`
	EventCount         int                `json:"event_count"`
	ChargedTotal       float64            `json:"charged_total"`       // 客户实扣合计（含所有 eligibility）
	CommissionTotal    float64            `json:"commission_total"`    // 全部事件佣金合计（含负数冲正）
	EligibleCommission float64            `json:"eligible_commission"` // 仅 eligible 且未入账的佣金（最可能次日入可用余额）
	HeldCommission     float64            `json:"held_commission"`     // 挂起中的佣金
	PostedCommission   float64            `json:"posted_commission"`   // 已入日账（T+1）的佣金
}

// ListRecentCommissions 返回近 N 分钟的佣金事件及统计。
// minutes <= 0 使用默认 10 分钟；> 1440（24h）截断到 1440 分钟。
func (s *AgentCommissionService) ListRecentCommissions(ctx context.Context, agentID int64, minutes, limit int) (*RecentCommissionWindow, error) {
	if minutes <= 0 {
		minutes = 10
	}
	if minutes > 24*60 {
		minutes = 24 * 60
	}
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	now := s.now()
	since := now.Add(-time.Duration(minutes) * time.Minute)
	events, err := s.repo.ListRecentEventsByAgent(ctx, agentID, since, limit)
	if err != nil {
		return nil, err
	}
	window := &RecentCommissionWindow{
		WindowMinutes: minutes,
		WindowStartAt: since,
		WindowEndAt:   now,
		Events:        events,
		EventCount:    len(events),
	}
	chargedD := decimal.Zero
	commissionD := decimal.Zero
	eligibleD := decimal.Zero
	heldD := decimal.Zero
	postedD := decimal.Zero
	for _, ev := range events {
		chargedD = chargedD.Add(decimal.NewFromFloat(ev.ChargedAmount))
		c := decimal.NewFromFloat(ev.Commission)
		commissionD = commissionD.Add(c)
		if ev.PostedStatementID != nil {
			postedD = postedD.Add(c)
			continue
		}
		switch ev.Eligibility {
		case "eligible", "":
			eligibleD = eligibleD.Add(c)
		case "held":
			heldD = heldD.Add(c)
		}
	}
	window.ChargedTotal = chargedD.Round(8).InexactFloat64()
	window.CommissionTotal = commissionD.Round(8).InexactFloat64()
	window.EligibleCommission = eligibleD.Round(8).InexactFloat64()
	window.HeldCommission = heldD.Round(8).InexactFloat64()
	window.PostedCommission = postedD.Round(8).InexactFloat64()
	return window, nil
}

// ============================= 辅助函数 =============================

func validateRateBounds(minBp, maxBp, defaultBp int) error {
	if minBp < 0 || maxBp < minBp || maxBp > AgentDiscountRateMax {
		return infraerrors.BadRequest("AGENT_RATE_BOUNDS_INVALID", "invalid rate bounds")
	}
	if defaultBp < minBp || defaultBp > maxBp {
		return infraerrors.BadRequest("AGENT_RATE_DEFAULT_INVALID", "default rate outside bounds")
	}
	return nil
}

func newInviteToken() (string, string, error) {
	buf := make([]byte, 24)
	if _, err := rand.Read(buf); err != nil {
		return "", "", err
	}
	token := hex.EncodeToString(buf)
	sum := sha256.Sum256([]byte(token))
	return token, hex.EncodeToString(sum[:]), nil
}

func hashInviteToken(token string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(token)))
	return hex.EncodeToString(sum[:])
}

func agentRandomHex(n int) string {
	buf := make([]byte, n)
	_, _ = rand.Read(buf)
	return hex.EncodeToString(buf)
}

func agentFirstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func containsString(xs []string, s string) bool {
	for _, x := range xs {
		if x == s {
			return true
		}
	}
	return false
}

func isValidWithdrawalTicket(s string) bool {
	if len(s) < 2 || len(s) > 28 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		ok := (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-'
		if !ok {
			return false
		}
	}
	return true
}

// BpToPercent 展示用：10000bp → "100%"；用于前端或日志。
func BpToPercent(bp int) string {
	return strconv.FormatFloat(float64(bp)/100.0, 'f', -1, 64) + "%"
}

// startOfDayInShanghai 返回 Asia/Shanghai 时区下 t 所在自然日的 00:00:00（UTC 表示）。
// 如果加载时区失败回退为 UTC+8 固定偏移，保证业务日边界不会漂移。
func startOfDayInShanghai(t time.Time) time.Time {
	loc, err := time.LoadLocation(AgentSettlementTimeZone)
	if err != nil {
		loc = time.FixedZone("CST", 8*3600)
	}
	in := t.In(loc)
	return time.Date(in.Year(), in.Month(), in.Day(), 0, 0, 0, 0, loc)
}
