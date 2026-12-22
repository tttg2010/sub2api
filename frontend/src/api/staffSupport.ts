/**
 * Admin / Support staff chat API — online sessions.
 * See docs/support/api-contract-admin.md § 2
 */
import { apiClient } from './client'

export type SessionState = 'waiting' | 'active' | 'closed'
export type ChatKind = 'text' | 'image' | 'markdown'
export type ChatFrom = 'user' | 'staff' | 'bot' | 'system'

export interface StaffSessionSummary {
  session_id: string
  user_id: number
  user_email: string
  user_display?: string
  state: SessionState
  assignee_id: number | null
  assignee_name: string | null
  last_message_preview: string
  last_message_at: string
  wait_seconds: number
  unread_staff: number
}

export interface StaffChatMessage {
  msg_id: string
  session_id: string
  from: ChatFrom
  staff_id?: number
  staff_name?: string
  kind: ChatKind
  content: string
  attachment_url?: string
  ts: string
}

export interface StaffSessionDetail {
  session_id: string
  state: SessionState
  user: { id: number; email: string; display: string }
  assignee_id: number | null
  assignee_name: string | null
  started_at: string
  ended_at?: string | null
  close_reason?: string | null
  messages: StaffChatMessage[]
}

export interface StaffUser {
  id: number
  email: string
  username?: string
  display?: string
}

export const staffSupportAPI = {
  async listSessions(params: { state?: SessionState | 'all' } = {}) {
    const { data } = await apiClient.get<{ items: StaffSessionSummary[] }>('/admin/support/sessions', { params })
    return data.items
  },

  async getSession(sessionId: string, params: { limit?: number; before_msg_id?: string } = {}) {
    const { data } = await apiClient.get<StaffSessionDetail>(
      `/admin/support/sessions/${sessionId}`,
      { params }
    )
    return data
  },

  async claim(sessionId: string) {
    const { data } = await apiClient.post<StaffSessionSummary>(`/admin/support/sessions/${sessionId}/claim`)
    return data
  },

  async transfer(sessionId: string, toStaffId: number) {
    const { data } = await apiClient.post<StaffSessionSummary>(
      `/admin/support/sessions/${sessionId}/transfer`,
      { to_staff_id: toStaffId }
    )
    return data
  },

  async close(sessionId: string, reason: string = 'resolved') {
    const { data } = await apiClient.post<{ ok: true }>(
      `/admin/support/sessions/${sessionId}/close`,
      { reason }
    )
    return data
  },

  async listStaff() {
    const { data } = await apiClient.get<{ items: StaffUser[] }>('/admin/support/staff')
    return data.items
  }
}

export default staffSupportAPI
