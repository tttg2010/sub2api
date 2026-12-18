package service

import (
	"context"
	"testing"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

// 建立代理 → 建报价 → 解析邀请 → 注册绑定 → 产生合格/排除事件 → 日结 → 提现全流程。
func TestAgentCommissionHappyPath(t *testing.T) {
	ctx := context.Background()
	repo := newAgentMemoryRepo()
	settings := &agentFakeSettings{enabled: true, baseBp: 3000}
	svc := NewAgentCommissionService(repo, settings)
	// 固定时钟方便校验业务日
	now := time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC)
	svc.SetClock(func() time.Time { return now })

	agent, err := svc.CreateAgent(ctx, CreateAgentInput{
		UserID:            101,
		Name:              "北岸科技",
		AllowMinRateBp:    3000,
		AllowMaxRateBp:    5000,
		DefaultSaleRateBp: 3500,
	})
	if err != nil {
		t.Fatalf("CreateAgent: %v", err)
	}
	if agent.ID == 0 {
		t.Fatalf("expected agent id")
	}

	// 低于底价应被拒
	if _, err := svc.CreateOffer(ctx, CreateOfferInput{AgentID: agent.ID, Label: "x", SaleRateBp: 2500}); err == nil {
		t.Fatalf("expected error for rate < base")
	}
	// 超出代理授权上限应被拒
	if _, err := svc.CreateOffer(ctx, CreateOfferInput{AgentID: agent.ID, Label: "x", SaleRateBp: 6000}); err == nil {
		t.Fatalf("expected error for rate above max")
	}

	created, err := svc.CreateOffer(ctx, CreateOfferInput{AgentID: agent.ID, Label: "标准", SaleRateBp: 3500, MaxUses: 1})
	if err != nil {
		t.Fatalf("CreateOffer: %v", err)
	}
	if created.Token == "" {
		t.Fatalf("expected token")
	}

	resolved, err := svc.ResolveInvite(ctx, created.Token)
	if err != nil {
		t.Fatalf("ResolveInvite: %v", err)
	}
	if resolved.SaleRateBp != 3500 || resolved.BaseRateBp != 3000 {
		t.Fatalf("resolved rates: %+v", resolved)
	}

	binding, err := svc.ConsumeIntent(ctx, resolved.IntentKey, 7701)
	if err != nil {
		t.Fatalf("ConsumeIntent: %v", err)
	}
	if binding.AgentID != agent.ID {
		t.Fatalf("binding agent mismatch")
	}

	// 第二次使用同一意向应失败
	if _, err := svc.ConsumeIntent(ctx, resolved.IntentKey, 7702); err == nil {
		t.Fatalf("expected intent replay rejected")
	}

	// 原价 100 → 客户实扣 35 → 佣金 5
	day := startOfDayInShanghai(now)
	inserted, err := svc.RecordCommission(ctx, CommissionEventInput{
		SourceKind: "usage", SourceKey: "req-1:apk-1",
		CustomerUserID: 7701, Currency: "USD",
		ListAmount: 100, ChargedAmount: 35, ServiceDay: day,
	})
	if err != nil || !inserted {
		t.Fatalf("RecordCommission: inserted=%v err=%v", inserted, err)
	}
	// 幂等：同 SourceKey 不再插入
	again, err := svc.RecordCommission(ctx, CommissionEventInput{
		SourceKind: "usage", SourceKey: "req-1:apk-1",
		CustomerUserID: 7701, Currency: "USD",
		ListAmount: 100, ChargedAmount: 35, ServiceDay: day,
	})
	if err != nil || again {
		t.Fatalf("expected idempotent no-op, got inserted=%v err=%v", again, err)
	}

	// 一笔同日的 held 事件，不参与日结
	if _, err := svc.RecordCommission(ctx, CommissionEventInput{
		SourceKind: "usage", SourceKey: "req-2:apk-1",
		CustomerUserID: 7701, Currency: "USD",
		ListAmount: 100, ChargedAmount: 35, ServiceDay: day,
		Eligibility: CommissionEligibilityHeld, HoldReason: "mixed-funds",
	}); err != nil {
		t.Fatalf("RecordCommission(held): %v", err)
	}

	posted, err := svc.Settle(ctx, day)
	if err != nil {
		t.Fatalf("Settle: %v", err)
	}
	if posted != 1 {
		t.Fatalf("expected 1 statement, got %d", posted)
	}

	// 重复 Settle 应不重复发佣金
	posted2, err := svc.Settle(ctx, day)
	if err != nil {
		t.Fatalf("Settle 2: %v", err)
	}
	if posted2 != 0 {
		t.Fatalf("expected idempotent settle, got %d", posted2)
	}

	wallet, err := svc.GetWallet(ctx, agent.ID, "USD")
	if err != nil {
		t.Fatalf("GetWallet: %v", err)
	}
	if wallet.Available != 5 {
		t.Fatalf("available = %v, want 5", wallet.Available)
	}

	// 提现：余额不足拒绝
	if _, err := svc.RegisterWithdrawal(ctx, RegisterWithdrawalInput{
		Ticket: "WX-01", AgentID: agent.ID, Amount: 100,
	}); infraerrors.Reason(err) != "WITHDRAWAL_NO_BALANCE" {
		t.Fatalf("expected WITHDRAWAL_NO_BALANCE, got %v", err)
	}
	ticket, err := svc.RegisterWithdrawal(ctx, RegisterWithdrawalInput{
		Ticket: "wx-02", AgentID: agent.ID, Amount: 5, CreatedBy: "svc1",
	})
	if err != nil {
		t.Fatalf("RegisterWithdrawal: %v", err)
	}
	if ticket.Ticket != "WX-02" {
		t.Fatalf("ticket normalized: %s", ticket.Ticket)
	}
	// 同 ticket 再登一次应冲突
	if _, err := svc.RegisterWithdrawal(ctx, RegisterWithdrawalInput{
		Ticket: "WX-02", AgentID: agent.ID, Amount: 5,
	}); infraerrors.Reason(err) != "WITHDRAWAL_TICKET_TAKEN" {
		t.Fatalf("expected WITHDRAWAL_TICKET_TAKEN, got %v", err)
	}

	// 直接跳过状态要拒绝
	if _, err := svc.TransitionWithdrawal(ctx, TransitionWithdrawalInput{
		WithdrawalID: ticket.ID, ToState: WithdrawalStatePaid, ExternalRef: "R1",
	}); infraerrors.Reason(err) != "WITHDRAWAL_STATE_INVALID" {
		t.Fatalf("expected invalid transition, got %v", err)
	}
	// 待审核 → 批准待付：占用余额
	approved, err := svc.TransitionWithdrawal(ctx, TransitionWithdrawalInput{
		WithdrawalID: ticket.ID, ToState: WithdrawalStateApproved, Actor: "mgr", ActorRole: "admin", Memo: "ok",
	})
	if err != nil {
		t.Fatalf("approve: %v", err)
	}
	if approved.State != WithdrawalStateApproved {
		t.Fatalf("state = %s", approved.State)
	}
	w2, _ := svc.GetWallet(ctx, agent.ID, "USD")
	if w2.Available != 0 || w2.Held != 5 {
		t.Fatalf("wallet after approve: %+v", w2)
	}

	// 批准待付 → 付款中 → 已支付
	if _, err := svc.TransitionWithdrawal(ctx, TransitionWithdrawalInput{
		WithdrawalID: ticket.ID, ToState: WithdrawalStatePaying, Actor: "cash", ActorRole: "finance", Memo: "wire",
	}); err != nil {
		t.Fatalf("paying: %v", err)
	}
	// 没给凭证应被拒
	if _, err := svc.TransitionWithdrawal(ctx, TransitionWithdrawalInput{
		WithdrawalID: ticket.ID, ToState: WithdrawalStatePaid, Actor: "cash", Memo: "w",
	}); infraerrors.Reason(err) != "WITHDRAWAL_REF_REQUIRED" {
		t.Fatalf("expected ref required, got %v", err)
	}
	paid, err := svc.TransitionWithdrawal(ctx, TransitionWithdrawalInput{
		WithdrawalID: ticket.ID, ToState: WithdrawalStatePaid, Actor: "cash", Memo: "w", ExternalRef: "REF-1",
	})
	if err != nil {
		t.Fatalf("paid: %v", err)
	}
	if paid.ExternalRef != "REF-1" {
		t.Fatalf("ref = %s", paid.ExternalRef)
	}
	w3, _ := svc.GetWallet(ctx, agent.ID, "USD")
	if w3.Available != 0 || w3.Held != 0 || w3.Paid != 5 {
		t.Fatalf("wallet after paid: %+v", w3)
	}

	// 已支付工单不能再推进
	if _, err := svc.TransitionWithdrawal(ctx, TransitionWithdrawalInput{
		WithdrawalID: ticket.ID, ToState: WithdrawalStateFailed, Actor: "x",
	}); infraerrors.Reason(err) != "WITHDRAWAL_STATE_INVALID" {
		t.Fatalf("expected terminal, got %v", err)
	}

	events, err := svc.ListWithdrawalEvents(ctx, ticket.ID)
	if err != nil {
		t.Fatalf("ListWithdrawalEvents: %v", err)
	}
	if len(events) != 4 { // 待审核 创建时有 1 条；之后 3 次 transition
		t.Fatalf("event count = %d", len(events))
	}
}

// 开关关闭时：ResolveInvite / RecordCommission / Settle 都应直接跳过。
func TestAgentCommissionDisabled(t *testing.T) {
	ctx := context.Background()
	repo := newAgentMemoryRepo()
	settings := &agentFakeSettings{enabled: false, baseBp: 3000}
	svc := NewAgentCommissionService(repo, settings)
	if svc.IsEnabled(ctx) {
		t.Fatal("expected disabled")
	}
	if _, err := svc.ResolveInvite(ctx, "ignored"); infraerrors.Reason(err) != "AGENT_FEATURE_DISABLED" {
		t.Fatalf("expected disabled error, got %v", err)
	}
	inserted, err := svc.RecordCommission(ctx, CommissionEventInput{
		SourceKind: "usage", SourceKey: "k", CustomerUserID: 1, ListAmount: 100, ChargedAmount: 35,
	})
	if err != nil || inserted {
		t.Fatalf("expected no-op when disabled")
	}
}

// 没有归属的客户不会产生佣金事件。
func TestRecordCommissionWithoutBinding(t *testing.T) {
	ctx := context.Background()
	repo := newAgentMemoryRepo()
	settings := &agentFakeSettings{enabled: true, baseBp: 3000}
	svc := NewAgentCommissionService(repo, settings)
	inserted, err := svc.RecordCommission(ctx, CommissionEventInput{
		SourceKind: "usage", SourceKey: "k", CustomerUserID: 999, ListAmount: 100, ChargedAmount: 35,
	})
	if err != nil {
		t.Fatalf("err = %v", err)
	}
	if inserted {
		t.Fatalf("expected no event")
	}
}

// 售价 3 折时佣金为 0，不出日账。
func TestCommissionAtBaseRateNoPayout(t *testing.T) {
	ctx := context.Background()
	repo := newAgentMemoryRepo()
	settings := &agentFakeSettings{enabled: true, baseBp: 3000}
	svc := NewAgentCommissionService(repo, settings)
	agent, _ := svc.CreateAgent(ctx, CreateAgentInput{UserID: 1, Name: "x", AllowMinRateBp: 3000, AllowMaxRateBp: 10000, DefaultSaleRateBp: 3000})
	offer, _ := svc.CreateOffer(ctx, CreateOfferInput{AgentID: agent.ID, Label: "base-only", SaleRateBp: 3000})
	resolved, _ := svc.ResolveInvite(ctx, offer.Token)
	if _, err := svc.ConsumeIntent(ctx, resolved.IntentKey, 55); err != nil {
		t.Fatalf("consume: %v", err)
	}
	day := startOfDayInShanghai(time.Now())
	if _, err := svc.RecordCommission(ctx, CommissionEventInput{
		SourceKind: "usage", SourceKey: "k1", CustomerUserID: 55,
		ListAmount: 100, ChargedAmount: 30, ServiceDay: day,
	}); err != nil {
		t.Fatalf("record: %v", err)
	}
	posted, _ := svc.Settle(ctx, day)
	if posted != 0 {
		t.Fatalf("expected 0 statements, got %d", posted)
	}
}
