/**
 * Admin / Support staff API — feedback workbench.
 * See docs/support/api-contract-admin.md
 */
import { apiClient } from './client'
import type { FeedbackType, FeedbackStatus } from './support'

export type FeedbackPriority = 'low' | 'normal' | 'high' | 'urgent'

export interface AdminFeedbackListItem {
  id: number
  type: FeedbackType
  title: string
  status: FeedbackStatus
  user_id: number
  user_email: string
  user_display: string
  assignee_id: number | null
  assignee_name: string | null
  has_new_user_reply: boolean
  priority?: FeedbackPriority
  created_at: string
  updated_at: string
}

export interface AdminFeedbackReply {
  id: number
  from: 'staff' | 'user' | 'system'
  staff_id?: number
  staff_name?: string
  content_md: string
  content_html?: string
  created_at: string
}

export interface AdminFeedbackDetail {
  id: number
  type: FeedbackType
  title: string
  content: string
  attachments: string[]
  status: FeedbackStatus
  assignee_id: number | null
  assignee_name: string | null
  internal_notes: string
  priority?: FeedbackPriority
  user: { id: number; email: string; display: string }
  meta: Record<string, string | undefined>
  replies: AdminFeedbackReply[]
  created_at: string
  updated_at: string
}

export interface AdminFeedbackListParams {
  status?: FeedbackStatus
  type?: FeedbackType
  q?: string
  assignee_id?: number | 'me'
  unread_only?: 0 | 1
  page?: number
  page_size?: number
}

export interface AdminFeedbackListResponse {
  items: AdminFeedbackListItem[]
  total: number
  page: number
  page_size: number
  counts_by_status: Record<FeedbackStatus, number>
}

export const adminSupportAPI = {
  async listFeedback(params: AdminFeedbackListParams = {}) {
    const { data } = await apiClient.get<AdminFeedbackListResponse>('/admin/support/feedback', { params })
    return data
  },

  async getFeedback(id: number) {
    const { data } = await apiClient.get<AdminFeedbackDetail>(`/admin/support/feedback/${id}`)
    return data
  },

  async reply(id: number, body: { content_md: string; transition_to?: FeedbackStatus }) {
    const { data } = await apiClient.post<{
      id: number
      status: FeedbackStatus
      reply: AdminFeedbackReply
    }>(`/admin/support/feedback/${id}/reply`, body)
    return data
  },

  async patch(id: number, body: Partial<Pick<AdminFeedbackDetail, 'status' | 'assignee_id' | 'internal_notes' | 'priority'>>) {
    const { data } = await apiClient.patch<AdminFeedbackDetail>(`/admin/support/feedback/${id}`, body)
    return data
  },

  async bulk(body: { ids: number[]; action: 'close' | 'assign'; assignee_id?: number }) {
    const { data } = await apiClient.post<{ updated: number }>('/admin/support/feedback/bulk', body)
    return data
  }
}

export default adminSupportAPI
