/**
 * V1.2 代理佣金系统（usmanta v2）接口。
 *
 * 结构约定：
 *  - 所有金额为 USD，8 位小数；前端展示时再舍入。
 *  - 折扣以基点（bp）传递：3000 = 3 折，3500 = 3.5 折。
 *  - 代理端可管理报价及受邀客户折扣；资金类写入均在管理端。
 */

import { apiClient } from './client'

// —— 共享类型 ——

export interface Agent {
  id: number
  user_id: number
  name: string
  status: 'active' | 'paused' | 'terminated'
  contract_version: string
  allow_min_rate_bp: number
  allow_max_rate_bp: number
  default_sale_rate_bp: number
  base_rate_bp: number
  contact: string
  payout_account: string
  payout_verified: boolean
  notes: string
  created_at: string
  updated_at: string
}

export interface AgentOffer {
  id: number
  agent_id: number
  label: string
  sale_rate_bp: number
  base_rate_bp: number
  status: 'active' | 'revoked'
  max_uses: number
  used_count: number
  expires_at: string | null
  created_at: string
  updated_at: string
}

export interface AgentWallet {
  agent_id: number
  currency: string
  available: number
  held: number
  paid: number
  updated_at: string
}

export interface WithdrawalTicket {
  id: number
  ticket: string
  agent_id: number
  currency: string
  amount: number
  state: string
  external_ref: string
  payout_memo: string
  created_by: string
  created_at: string
  updated_at: string
}

export interface WithdrawalEvent {
  id: number
  withdrawal_id: number
  from_state: string
  to_state: string
  actor: string
  actor_role: string
  memo: string
  created_at: string
}

export interface CustomerSummary {
  customer_user_id: number
  masked_email: string
  offer_label: string
  bound_at: string
  sale_rate_bp: number
  charged_total: number
  commission_total: number
  source: string
  ended_at: string | null
  can_edit_rate: boolean
  customer_rate_managed: boolean
  effective_min_rate_bp: number
  effective_max_rate_bp: number
}

export interface CustomerRateUpdate {
  customer_user_id: number
  customer_rate_managed: boolean
  sale_rate_bp: number
  previous_sale_rate_bp: number
  effective_min_rate_bp: number
  effective_max_rate_bp: number
}

export interface Statement {
  id: number
  agent_id: number
  service_day: string
  currency: string
  revision: number
  event_count: number
  gross_charged: number
  base_total: number
  commission_total: number
  adjustment_total: number
  net_total: number
  status: string
  posted_at: string
}

export interface CommissionEvent {
  id: number
  agent_id: number
  customer_user_id: number
  source_kind: string
  source_key: string
  service_day: string
  currency: string
  list_amount: number
  charged_amount: number
  base_amount: number
  commission: number
  sale_rate_bp: number
  base_rate_bp: number
  eligibility: string
  hold_reason: string
  posted_statement_id?: number | null
  created_at: string
}

export interface RecentCommissionWindow {
  window_minutes: number
  window_start_at: string
  window_end_at: string
  events: CommissionEvent[]
  event_count: number
  charged_total: number
  commission_total: number
  eligible_commission: number
  held_commission: number
  posted_commission: number
}

export interface SupportContact {
  handle: string
  qr_url: string
  note: string
}

export interface CreateOfferResult {
  offer: AgentOffer
  token: string
  affiliate_code?: string
}

export interface InviteResolveResult {
  agent_name: string
  offer_label: string
  sale_rate_bp: number
  intent_key: string
  expires_at: string
}

// —— 代理端（基于登录用户） ——

export const agentCommissionAPI = {
  getSelf: () => apiClient.get<Agent>('/agent-commission/me').then(r => r.data),
  getWallet: (currency = 'USD') =>
    apiClient.get<AgentWallet>('/agent-commission/wallet', { params: { currency } }).then(r => r.data),
  listStatements: (params: { page?: number; page_size?: number } = {}) =>
    apiClient
      .get<{ items: Statement[]; total: number }>('/agent-commission/statements', { params })
      .then(r => r.data),
  // V1.2 近 N 分钟实时佣金，默认 10 分钟。
  recentCommissions: (params: { minutes?: number; limit?: number } = {}) =>
    apiClient
      .get<RecentCommissionWindow>('/agent-commission/recent-commissions', { params })
      .then(r => r.data),
  listCustomers: (params: { page?: number; page_size?: number } = {}) =>
    apiClient
      .get<{ items: CustomerSummary[]; total: number }>('/agent-commission/customers', { params })
      .then(r => r.data),
  updateCustomerRate: (
    customerId: number,
    body: { sale_rate_bp: number; expected_sale_rate_bp: number }
  ) => apiClient.patch<CustomerRateUpdate>(`/agent-commission/customers/${customerId}/rate`, body).then(r => r.data),
  listOffers: () => apiClient.get<AgentOffer[]>('/agent-commission/offers').then(r => r.data),
  createOffer: (body: { label: string; sale_rate_bp: number; max_uses?: number }) =>
    apiClient
      .post<CreateOfferResult>('/agent-commission/offers', body)
      .then(r => r.data),
  revokeOffer: (id: number) => apiClient.delete(`/agent-commission/offers/${id}`),
  listWithdrawals: (params: { page?: number; page_size?: number } = {}) =>
    apiClient
      .get<{ items: WithdrawalTicket[]; total: number }>('/agent-commission/withdrawals', { params })
      .then(r => r.data),
  getSupportContact: () =>
    apiClient.get<SupportContact>('/agent-commission/support').then(r => r.data)
}

// —— 公开：注册前解析报价令牌（不需要认证） ——

export function resolveInvite(token: string) {
  return apiClient.post<InviteResolveResult>('/invites/resolve', { token }).then(r => r.data)
}

// —— 管理端 ——

export const agentCommissionAdminAPI = {
  listAgents: (params: { page?: number; page_size?: number; status?: string } = {}) =>
    apiClient
      .get<{ items: Agent[]; total: number }>('/admin/agent-commission/agents', { params })
      .then(r => r.data),
  createAgent: (body: {
    user_id: number
    name: string
    allow_min_rate_bp: number
    allow_max_rate_bp: number
    default_sale_rate_bp: number
    contact?: string
    notes?: string
  }) => apiClient.post<Agent>('/admin/agent-commission/agents', body).then(r => r.data),
  getAgent: (id: number) => apiClient.get<Agent>(`/admin/agent-commission/agents/${id}`).then(r => r.data),
  updateStatus: (id: number, status: 'active' | 'paused' | 'terminated') =>
    apiClient
      .patch<Agent>(`/admin/agent-commission/agents/${id}/status`, { status })
      .then(r => r.data),
  // V1.2 管理员编辑代理档案：字段 undefined 代表「不改」，由服务端按 PATCH 语义合并
  updateAgent: (
    id: number,
    body: {
      name?: string
      allow_min_rate_bp?: number
      allow_max_rate_bp?: number
      default_sale_rate_bp?: number
      contact?: string
      notes?: string
      contract_version?: string
      payout_account?: string
    }
  ) =>
    apiClient.patch<Agent>(`/admin/agent-commission/agents/${id}`, body).then(r => r.data),
  createOffer: (
    id: number,
    body: { label: string; sale_rate_bp: number; max_uses?: number }
  ) =>
    apiClient
      .post<CreateOfferResult>(
        `/admin/agent-commission/agents/${id}/offers`,
        body
      )
      .then(r => r.data),
  listOffers: (id: number) =>
    apiClient
      .get<AgentOffer[]>(`/admin/agent-commission/agents/${id}/offers`)
      .then(r => r.data),
  revokeOffer: (id: number, offerId: number) =>
    apiClient.delete(`/admin/agent-commission/agents/${id}/offers/${offerId}`),
  listAgentCustomers: (id: number, params: { page?: number; page_size?: number } = {}) =>
    apiClient
      .get<{ items: CustomerSummary[]; total: number }>(
        `/admin/agent-commission/agents/${id}/customers`,
        { params }
      )
      .then(r => r.data),
  listAgentStatements: (id: number, params: { page?: number; page_size?: number } = {}) =>
    apiClient
      .get<{ items: Statement[]; total: number }>(
        `/admin/agent-commission/agents/${id}/statements`,
        { params }
      )
      .then(r => r.data),
  recentCommissions: (id: number, params: { minutes?: number; limit?: number } = {}) =>
    apiClient
      .get<RecentCommissionWindow>(
        `/admin/agent-commission/agents/${id}/recent-commissions`,
        { params }
      )
      .then(r => r.data),
  registerWithdrawal: (body: {
    ticket: string
    agent_id: number
    amount: number
    currency?: string
    memo?: string
  }) =>
    apiClient
      .post<WithdrawalTicket>('/admin/agent-commission/withdrawals', body)
      .then(r => r.data),
  listWithdrawals: (
    params: { page?: number; page_size?: number; agent_id?: number; state?: string } = {}
  ) =>
    apiClient
      .get<{ items: WithdrawalTicket[]; total: number }>(
        '/admin/agent-commission/withdrawals',
        { params }
      )
      .then(r => r.data),
  getWithdrawalEvents: (id: number) =>
    apiClient
      .get<WithdrawalEvent[]>(`/admin/agent-commission/withdrawals/${id}/events`)
      .then(r => r.data),
  transitionWithdrawal: (
    id: number,
    body: { to_state: string; memo?: string; external_ref?: string }
  ) =>
    apiClient
      .post<WithdrawalTicket>(`/admin/agent-commission/withdrawals/${id}/transition`, body)
      .then(r => r.data)
}

// —— 展示工具 ——

export function formatBpAsDiscount(bp: number): string {
  // 3500 → "3.5 折"
  const value = Math.round(bp) / 1000
  return `${Number(value.toFixed(2))} 折`
}

export function formatBpAsPercent(bp: number): string {
  // 3500 → "35%"
  return `${Number((bp / 100).toFixed(2))}%`
}

export function formatCurrency(amount: number, currency = 'USD'): string {
  try {
    return new Intl.NumberFormat('en-US', { style: 'currency', currency }).format(amount)
  } catch {
    return `${amount.toFixed(2)} ${currency}`
  }
}
