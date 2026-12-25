package service

import (
	"context"
	"sort"
	"sync"
	"time"
)

// agentMemoryRepo 用于服务层单元测试，内部用一组 slice/map 模拟 PostgreSQL 的
// 幂等与唯一性语义。生产实现见 repository/agent_commission_repo.go。
type agentMemoryRepo struct {
	globalBase  int
	mu          sync.Mutex
	nextAgentID int64
	nextOfferID int64
	nextBindID  int64
	nextEventID int64
	nextStmtID  int64
	nextWdID    int64
	nextWdEvID  int64

	agents        map[int64]*Agent
	agentsByUser  map[int64]*Agent
	offers        map[int64]*AgentOffer
	offersByToken map[string]*AgentOffer
	intents       map[string]*AgentSignupIntent
	bindings      map[int64]*AgentBinding
	events        map[int64]*CommissionEvent
	eventsByKey   map[string]int64
	statements    map[int64]*AgentStatementSummary
	wallets       map[string]*AgentWallet
	walletEntries map[string]WalletMutation
	withdrawals   map[int64]*WithdrawalTicket
	ticketsByName map[string]int64
	refIdx        map[string]struct{}
	wdEvents      map[int64][]*WithdrawalEvent
}

func newAgentMemoryRepo() *agentMemoryRepo {
	return &agentMemoryRepo{
		agents:        map[int64]*Agent{},
		agentsByUser:  map[int64]*Agent{},
		offers:        map[int64]*AgentOffer{},
		offersByToken: map[string]*AgentOffer{},
		intents:       map[string]*AgentSignupIntent{},
		bindings:      map[int64]*AgentBinding{},
		events:        map[int64]*CommissionEvent{},
		eventsByKey:   map[string]int64{},
		statements:    map[int64]*AgentStatementSummary{},
		wallets:       map[string]*AgentWallet{},
		walletEntries: map[string]WalletMutation{},
		withdrawals:   map[int64]*WithdrawalTicket{},
		ticketsByName: map[string]int64{},
		refIdx:        map[string]struct{}{},
		wdEvents:      map[int64][]*WithdrawalEvent{},
	}
}

func walletKey(agent int64, currency string) string {
	return currency + "|" + string(rune(agent))
}

func (r *agentMemoryRepo) WithSettlement(ctx context.Context, _ time.Time, fn func(AgentSettlementRepository) error) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	// Private working state models rollback and prevents reads of uncommitted
	// wallet/event changes. Its methods lock a different mutex.
	tx := newAgentMemoryRepo()
	tx.nextStmtID = r.nextStmtID
	for id, v := range r.events {
		cp := *v
		tx.events[id] = &cp
	}
	for id, v := range r.statements {
		cp := *v
		tx.statements[id] = &cp
	}
	for id, v := range r.wallets {
		cp := *v
		tx.wallets[id] = &cp
	}
	for id, v := range r.walletEntries {
		tx.walletEntries[id] = v
	}
	if err := fn(tx); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	r.nextStmtID, r.events, r.statements = tx.nextStmtID, tx.events, tx.statements
	r.wallets, r.walletEntries = tx.wallets, tx.walletEntries
	return nil
}

// ================== Agents =====================================================

func (r *agentMemoryRepo) CreateAgent(_ context.Context, a *Agent) (*Agent, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.agentsByUser[a.UserID]; ok {
		return nil, ErrAgentDuplicateUser
	}
	r.nextAgentID++
	cp := *a
	cp.ID = r.nextAgentID
	cp.CreatedAt = time.Now()
	cp.UpdatedAt = cp.CreatedAt
	r.agents[cp.ID] = &cp
	r.agentsByUser[cp.UserID] = &cp
	return &cp, nil
}

func (r *agentMemoryRepo) UpdateAgent(_ context.Context, a *Agent) (*Agent, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.agents[a.ID]; !ok {
		return nil, ErrAgentNotFound
	}
	cp := *a
	cp.UpdatedAt = time.Now()
	r.agents[cp.ID] = &cp
	r.agentsByUser[cp.UserID] = &cp
	return &cp, nil
}

func (r *agentMemoryRepo) GetAgent(_ context.Context, id int64) (*Agent, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if a, ok := r.agents[id]; ok {
		cp := *a
		return &cp, nil
	}
	return nil, ErrAgentNotFound
}

func (r *agentMemoryRepo) GetAgentByUserID(_ context.Context, userID int64) (*Agent, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if a, ok := r.agentsByUser[userID]; ok {
		cp := *a
		return &cp, nil
	}
	return nil, ErrAgentNotFound
}

func (r *agentMemoryRepo) ListAgents(_ context.Context, status string, page, pageSize int) ([]*Agent, int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]*Agent, 0, len(r.agents))
	for _, a := range r.agents {
		if status != "" && a.Status != status {
			continue
		}
		cp := *a
		out = append(out, &cp)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID > out[j].ID })
	total := len(out)
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 20
	}
	start := (page - 1) * pageSize
	if start >= total {
		return nil, total, nil
	}
	end := start + pageSize
	if end > total {
		end = total
	}
	return out[start:end], total, nil
}

// ================== Offers =====================================================

func (r *agentMemoryRepo) CreateOffer(_ context.Context, o *AgentOffer, tokenHash string) (*AgentOffer, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.offersByToken[tokenHash]; ok {
		// token 碰撞概率可以忽略，这里演示唯一约束
		return nil, ErrAgentOfferExhausted
	}
	r.nextOfferID++
	cp := *o
	cp.ID = r.nextOfferID
	cp.CreatedAt = time.Now()
	cp.UpdatedAt = cp.CreatedAt
	r.offers[cp.ID] = &cp
	r.offersByToken[tokenHash] = &cp
	return &cp, nil
}

func (r *agentMemoryRepo) RevokeOffer(_ context.Context, agentID, offerID int64) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	o, ok := r.offers[offerID]
	if !ok || o.AgentID != agentID {
		return ErrAgentOfferNotFound
	}
	o.Status = AgentOfferStatusRevoked
	o.UpdatedAt = time.Now()
	return nil
}

func (r *agentMemoryRepo) GetOfferByTokenHash(_ context.Context, tokenHash string) (*AgentOffer, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if o, ok := r.offersByToken[tokenHash]; ok {
		cp := *o
		return &cp, nil
	}
	return nil, ErrAgentOfferNotFound
}

func (r *agentMemoryRepo) ListOffers(_ context.Context, agentID int64) ([]*AgentOffer, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]*AgentOffer, 0)
	for _, o := range r.offers {
		if o.AgentID == agentID {
			cp := *o
			out = append(out, &cp)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID > out[j].ID })
	return out, nil
}

// ================== Intents & Bindings =========================================

func (r *agentMemoryRepo) CreateSignupIntent(_ context.Context, intent *AgentSignupIntent, _ int64) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	cp := *intent
	r.intents[cp.IntentKey] = &cp
	return nil
}

func (r *agentMemoryRepo) ConsumeSignupIntent(_ context.Context, intentKey string, customerUserID int64) (*AgentSignupIntent, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	intent, ok := r.intents[intentKey]
	if !ok {
		return nil, ErrAgentIntentInvalid
	}
	// 避免被重复消费
	delete(r.intents, intentKey)
	offer, ok := r.offers[intent.OfferID]
	if !ok {
		return nil, ErrAgentOfferNotFound
	}
	if offer.Status != AgentOfferStatusActive {
		return nil, ErrAgentOfferRevoked
	}
	if offer.MaxUses > 0 && offer.UsedCount >= offer.MaxUses {
		return nil, ErrAgentOfferExhausted
	}
	offer.UsedCount++
	_ = customerUserID
	cp := *intent
	return &cp, nil
}

func (r *agentMemoryRepo) CreateBinding(_ context.Context, b *AgentBinding) (*AgentBinding, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, existing := range r.bindings {
		if existing.CustomerUserID == b.CustomerUserID && existing.EndedAt == nil {
			return nil, ErrAgentBindingExists
		}
	}
	r.nextBindID++
	cp := *b
	cp.ID = r.nextBindID
	r.bindings[cp.ID] = &cp
	return &cp, nil
}

func (r *agentMemoryRepo) GetBindingByCustomer(_ context.Context, customerUserID int64) (*AgentBinding, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, b := range r.bindings {
		if b.CustomerUserID == customerUserID && b.EndedAt == nil {
			cp := *b
			return &cp, nil
		}
	}
	return nil, ErrAgentBindingNotFound
}

// ================== Commission events & statements ============================

func (r *agentMemoryRepo) InsertCommissionEvent(_ context.Context, ev *CommissionEvent) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	key := ev.SourceKind + "|" + ev.SourceKey
	if _, ok := r.eventsByKey[key]; ok {
		return false, nil
	}
	r.nextEventID++
	cp := *ev
	cp.ID = r.nextEventID
	cp.CreatedAt = time.Now()
	r.events[cp.ID] = &cp
	r.eventsByKey[key] = cp.ID
	return true, nil
}

func (r *agentMemoryRepo) ListPendingEvents(_ context.Context, serviceDay time.Time) ([]*CommissionEvent, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	day := serviceDay.Format("2006-01-02")
	out := make([]*CommissionEvent, 0)
	for _, ev := range r.events {
		if ev.ServiceDay.Format("2006-01-02") != day {
			continue
		}
		if ev.PostedStatementID != nil {
			continue
		}
		cp := *ev
		out = append(out, &cp)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func (r *agentMemoryRepo) ListRecentEventsByAgent(_ context.Context, agentID int64, since time.Time, limit int) ([]*CommissionEvent, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if limit <= 0 {
		limit = 100
	}
	out := make([]*CommissionEvent, 0)
	for _, ev := range r.events {
		if ev.AgentID != agentID {
			continue
		}
		if ev.CreatedAt.Before(since) {
			continue
		}
		cp := *ev
		out = append(out, &cp)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID > out[j].ID })
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (r *agentMemoryRepo) MarkEventsPosted(_ context.Context, statementID int64, eventIDs []int64) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, id := range eventIDs {
		if ev, ok := r.events[id]; ok {
			sid := statementID
			ev.PostedStatementID = &sid
		}
	}
	return nil
}

func (r *agentMemoryRepo) CreateStatement(_ context.Context, s *AgentStatementSummary, businessKey, memo string) (*AgentStatementSummary, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.nextStmtID++
	cp := *s
	cp.ID = r.nextStmtID
	r.statements[cp.ID] = &cp
	// 同事务更新钱包
	key := businessKey
	if _, dup := r.walletEntries[cp.Currency+":"+key]; !dup {
		r.walletEntries[cp.Currency+":"+key] = WalletMutation{BusinessKey: key, Memo: memo}
		wk := walletKey(cp.AgentID, cp.Currency)
		w, ok := r.wallets[wk]
		if !ok {
			w = &AgentWallet{AgentID: cp.AgentID, Currency: cp.Currency}
			r.wallets[wk] = w
		}
		w.Available += cp.NetTotal
		w.UpdatedAt = time.Now()
	}
	return &cp, nil
}

func (r *agentMemoryRepo) NextStatementRevision(_ context.Context, agentID int64, serviceDay time.Time, currency string) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	day := serviceDay.Format("2006-01-02")
	next := 1
	for _, st := range r.statements {
		if st.AgentID != agentID || st.Currency != currency {
			continue
		}
		if st.ServiceDay.Format("2006-01-02") != day {
			continue
		}
		if st.Revision >= next {
			next = st.Revision + 1
		}
	}
	return next, nil
}

func (r *agentMemoryRepo) ListStatementsByAgent(_ context.Context, agentID int64, page, pageSize int) ([]*AgentStatementSummary, int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]*AgentStatementSummary, 0)
	for _, st := range r.statements {
		if st.AgentID != agentID {
			continue
		}
		cp := *st
		out = append(out, &cp)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ServiceDay.After(out[j].ServiceDay) })
	total := len(out)
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 20
	}
	start := (page - 1) * pageSize
	if start >= total {
		return nil, total, nil
	}
	end := start + pageSize
	if end > total {
		end = total
	}
	return out[start:end], total, nil
}

// ================== Wallet =====================================================

func (r *agentMemoryRepo) ApplyWalletMutation(_ context.Context, m WalletMutation) (*AgentWallet, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	key := m.Currency + ":" + m.BusinessKey
	if _, dup := r.walletEntries[key]; dup {
		return r.walletLocked(m.AgentID, m.Currency), nil
	}
	r.walletEntries[key] = m
	w := r.walletLocked(m.AgentID, m.Currency)
	w.Available += m.AvailableDelta
	w.Held += m.HeldDelta
	w.Paid += m.PaidDelta
	w.UpdatedAt = time.Now()
	cp := *w
	return &cp, nil
}

func (r *agentMemoryRepo) walletLocked(agentID int64, currency string) *AgentWallet {
	wk := walletKey(agentID, currency)
	w, ok := r.wallets[wk]
	if !ok {
		w = &AgentWallet{AgentID: agentID, Currency: currency}
		r.wallets[wk] = w
	}
	return w
}

func (r *agentMemoryRepo) GetWallet(_ context.Context, agentID int64, currency string) (*AgentWallet, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	w := r.walletLocked(agentID, currency)
	cp := *w
	return &cp, nil
}

// ================== Withdrawals ================================================

func (r *agentMemoryRepo) CreateWithdrawal(_ context.Context, w *WithdrawalTicket) (*WithdrawalTicket, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.ticketsByName[w.Ticket]; ok {
		return nil, ErrWithdrawalTicketTaken
	}
	r.nextWdID++
	cp := *w
	cp.ID = r.nextWdID
	cp.CreatedAt = time.Now()
	cp.UpdatedAt = cp.CreatedAt
	r.withdrawals[cp.ID] = &cp
	r.ticketsByName[cp.Ticket] = cp.ID
	r.wdEvents[cp.ID] = append(r.wdEvents[cp.ID], &WithdrawalEvent{
		WithdrawalID: cp.ID, ToState: cp.State, Actor: cp.CreatedBy, CreatedAt: cp.CreatedAt,
	})
	return &cp, nil
}

func (r *agentMemoryRepo) GetWithdrawal(_ context.Context, id int64) (*WithdrawalTicket, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if w, ok := r.withdrawals[id]; ok {
		cp := *w
		return &cp, nil
	}
	return nil, ErrWithdrawalNotFound
}

func (r *agentMemoryRepo) GetWithdrawalByTicket(_ context.Context, ticket string) (*WithdrawalTicket, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if id, ok := r.ticketsByName[ticket]; ok {
		if w, exists := r.withdrawals[id]; exists {
			cp := *w
			return &cp, nil
		}
	}
	return nil, ErrWithdrawalNotFound
}

func (r *agentMemoryRepo) ListWithdrawals(_ context.Context, f WithdrawalFilter) ([]*WithdrawalTicket, int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]*WithdrawalTicket, 0)
	for _, w := range r.withdrawals {
		if f.AgentID != 0 && w.AgentID != f.AgentID {
			continue
		}
		if f.State != "" && w.State != f.State {
			continue
		}
		cp := *w
		out = append(out, &cp)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID > out[j].ID })
	total := len(out)
	if f.Page <= 0 {
		f.Page = 1
	}
	if f.PageSize <= 0 {
		f.PageSize = 20
	}
	start := (f.Page - 1) * f.PageSize
	if start >= total {
		return nil, total, nil
	}
	end := start + f.PageSize
	if end > total {
		end = total
	}
	return out[start:end], total, nil
}

func (r *agentMemoryRepo) TransitionWithdrawal(_ context.Context, cmd WithdrawalTransitionCmd) (*WithdrawalTicket, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	w, ok := r.withdrawals[cmd.WithdrawalID]
	if !ok {
		return nil, ErrWithdrawalNotFound
	}
	if w.State != cmd.FromState {
		return nil, ErrWithdrawalStateInvalid
	}
	// 幂等防重放的「相同状态推进」交由服务层做，这里只再加一层 ref 唯一检查。
	if cmd.ToState == WithdrawalStatePaid && cmd.ExternalRef != "" {
		if _, dup := r.refIdx[cmd.ExternalRef]; dup {
			return nil, ErrWithdrawalDuplicateRef
		}
	}
	// 钱包联动
	wk := walletKey(w.AgentID, w.Currency)
	wallet := r.walletLocked(w.AgentID, w.Currency)
	prevHold := isHoldState(cmd.FromState)
	nowHold := isHoldState(cmd.ToState)
	switch {
	case !prevHold && nowHold:
		if wallet.Available < w.Amount {
			return nil, ErrWithdrawalNoBalance
		}
		wallet.Available -= w.Amount
		wallet.Held += w.Amount
	case prevHold && !nowHold && cmd.ToState == WithdrawalStatePaid:
		wallet.Held -= w.Amount
		wallet.Paid += w.Amount
	case prevHold && !nowHold:
		wallet.Held -= w.Amount
		wallet.Available += w.Amount
	}
	wallet.UpdatedAt = time.Now()
	_ = wk
	// 更新工单
	w.State = cmd.ToState
	if cmd.ExternalRef != "" {
		w.ExternalRef = cmd.ExternalRef
		if cmd.ToState == WithdrawalStatePaid {
			r.refIdx[cmd.ExternalRef] = struct{}{}
		}
	}
	w.UpdatedAt = time.Now()
	r.nextWdEvID++
	r.wdEvents[w.ID] = append(r.wdEvents[w.ID], &WithdrawalEvent{
		ID: r.nextWdEvID, WithdrawalID: w.ID, FromState: cmd.FromState, ToState: cmd.ToState,
		Actor: cmd.Actor, ActorRole: cmd.ActorRole, Memo: cmd.Memo, CreatedAt: time.Now(),
	})
	cp := *w
	return &cp, nil
}

func (r *agentMemoryRepo) ListWithdrawalEvents(_ context.Context, withdrawalID int64) ([]*WithdrawalEvent, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	events := r.wdEvents[withdrawalID]
	out := make([]*WithdrawalEvent, 0, len(events))
	for _, ev := range events {
		cp := *ev
		out = append(out, &cp)
	}
	return out, nil
}

// ================== Agent customer summaries ===================================

func (r *agentMemoryRepo) ListAgentCustomers(_ context.Context, agentID int64, page, pageSize int) ([]*AgentCustomerSummary, int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	totals := map[int64]*AgentCustomerSummary{}
	for _, b := range r.bindings {
		if b.AgentID != agentID {
			continue
		}
		totals[b.CustomerUserID] = &AgentCustomerSummary{
			CustomerUserID: b.CustomerUserID,
			BoundAt:        b.BoundAt,
			SaleRateBp:     b.SaleRateBp,
			BaseRateBp:     b.BaseRateBp, Source: b.Source, EndedAt: b.EndedAt, CustomerRateManaged: b.CustomerRateManaged,
		}
	}
	for _, ev := range r.events {
		if ev.AgentID != agentID {
			continue
		}
		cs, ok := totals[ev.CustomerUserID]
		if !ok {
			cs = &AgentCustomerSummary{CustomerUserID: ev.CustomerUserID}
			totals[ev.CustomerUserID] = cs
		}
		cs.ChargedTotal += ev.ChargedAmount
		cs.CommissionTotal += ev.Commission
	}
	out := make([]*AgentCustomerSummary, 0, len(totals))
	for _, cs := range totals {
		out = append(out, cs)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CustomerUserID < out[j].CustomerUserID })
	total := len(out)
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 20
	}
	start := (page - 1) * pageSize
	if start >= total {
		return nil, total, nil
	}
	end := start + pageSize
	if end > total {
		end = total
	}
	return out[start:end], total, nil
}

func isHoldState(state string) bool {
	_, ok := WithdrawalHoldStates[state]
	return ok
}

func (r *agentMemoryRepo) GetBillingBinding(ctx context.Context, customerID int64) (*AgentBinding, error) {
	b, err := r.GetBindingByCustomer(ctx, customerID)
	if err == ErrAgentBindingNotFound || (b != nil && b.EndedAt != nil) {
		return nil, nil
	}
	return b, err
}

func (r *agentMemoryRepo) UpdateCustomerRate(_ context.Context, in UpdateAgentCustomerRateInput) (*AgentCustomerRateResult, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	a := r.agentsByUser[in.ActorUserID]
	if a == nil {
		return nil, ErrAgentNotFound
	}
	var b *AgentBinding
	for _, candidate := range r.bindings {
		if candidate.CustomerUserID == in.CustomerUserID {
			b = candidate
			break
		}
	}
	base := r.globalBase
	if base == 0 {
		base = 3000
	}
	if err := ValidateAgentCustomerRate(a, b, base, in); err != nil {
		return nil, err
	}
	lo, hi := AgentCustomerRateBounds(a, base, b.BaseRateBp)
	result := &AgentCustomerRateResult{CustomerRateManaged: true, CustomerUserID: b.CustomerUserID, PreviousSaleRateBp: b.SaleRateBp, SaleRateBp: in.SaleRateBp, EffectiveMinRateBp: lo, EffectiveMaxRateBp: hi}
	b.SaleRateBp = in.SaleRateBp
	b.CustomerRateManaged = true
	return result, nil
}

// =========== 测试用假 Settings ==================================================

type agentFakeSettings struct {
	enabled bool
	baseBp  int
	contact AgentSupportContact
}

func (f *agentFakeSettings) IsAgentCommissionEnabled(context.Context) bool { return f.enabled }
func (f *agentFakeSettings) GetAgentDefaultBaseRateBp(context.Context) int { return f.baseBp }
func (f *agentFakeSettings) GetAgentSupportWeChat(context.Context) AgentSupportContact {
	return f.contact
}
