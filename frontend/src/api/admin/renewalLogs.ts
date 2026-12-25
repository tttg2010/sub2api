import { apiClient } from '../client'

export interface RenewalSummary {
  enabled: boolean
  check_interval_minutes: number
  refresh_before_expiry_hours: number
  retention_days: number
  summary: {
    observed_at: string
    total_accounts: number
    oauth_accounts: number
    error_accounts: number
    success_24h: number
    renewed_accounts_24h: number
    failed_24h: number
    failed_accounts_24h: number
    history_since: string | null
  }
}
export interface RenewalCycle {
  id: string
  started_at: string
  finished_at: string | null
  status: string
  reason: string
  total_accounts: number
  counts: { checked: number; success: number; failed: number; skipped: number; not_due: number; running: number }
}
export interface RenewalEntry {
  cycle_id: string
  account_id: number
  account_name: string
  platform: string
  status: string
  started_at: string
  finished_at: string | null
  old_expires_at: string | null
  new_expires_at: string | null
  reason: string
}
export interface RenewalPage<T> { items: T[]; total: number; page: number; page_size: number }
export interface RenewalQuery {
  page: number
  page_size: number
  start_time?: string
  end_time?: string
  account_id?: number
  status?: string
  cycle_id?: string
}
export const renewalLogs = {
  async summary() { return (await apiClient.get<RenewalSummary>('/admin/oauth-renewal-logs/summary')).data },
  async cycles(params: RenewalQuery) { return (await apiClient.get<RenewalPage<RenewalCycle>>('/admin/oauth-renewal-logs/cycles', { params })).data },
  async entries(params: RenewalQuery) { return (await apiClient.get<RenewalPage<RenewalEntry>>('/admin/oauth-renewal-logs/entries', { params })).data }
}
