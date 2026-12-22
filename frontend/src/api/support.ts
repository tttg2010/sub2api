/**
 * Support API (feedback + chat upload + agent status)
 * See docs/support/api-contract.md
 */
import { apiClient } from './client'

export type FeedbackType = 'bug' | 'feature' | 'performance' | 'other'
export type FeedbackStatus = 'pending' | 'processing' | 'replied' | 'closed'

export interface FeedbackMeta {
  url?: string
  ua?: string
  viewport?: string
  locale?: string
  app_version?: string
}

export interface FeedbackCreatePayload {
  type: FeedbackType
  title: string
  content: string
  attachments?: string[]
  contact_email?: string
  meta?: FeedbackMeta
}

export interface FeedbackListItem {
  id: number
  type: FeedbackType
  title: string
  status: FeedbackStatus
  unread_reply: boolean
  created_at: string
  updated_at: string
}

export interface FeedbackReply {
  id: number
  from: 'staff' | 'system'
  staff_name?: string
  content: string
  created_at: string
}

export interface FeedbackDetail extends FeedbackListItem {
  content: string
  attachments: string[]
  meta: FeedbackMeta
  replies: FeedbackReply[]
}

export interface AgentStatus {
  online: boolean
  online_count: number
  avg_wait_minutes: number
  business_hours: string
  timezone: string
}

export interface FaqItem {
  id: string
  question: string
  answer_md: string
  keywords: string[]
}

export interface UploadResult {
  url: string
  name: string
  size: number
  mime: string
}

export const supportAPI = {
  async createFeedback(payload: FeedbackCreatePayload) {
    const { data } = await apiClient.post<{ id: number; status: FeedbackStatus; created_at: string }>(
      '/support/feedback',
      payload
    )
    return data
  },

  async listMyFeedback(params: { page?: number; page_size?: number; status?: FeedbackStatus } = {}) {
    const { data } = await apiClient.get<{
      items: FeedbackListItem[]
      total: number
      page: number
      page_size: number
    }>('/support/feedback/mine', { params })
    return data
  },

  async getFeedback(id: number) {
    const { data } = await apiClient.get<FeedbackDetail>(`/support/feedback/${id}`)
    return data
  },

  async markFeedbackRead(id: number) {
    const { data } = await apiClient.post<{ message: string }>(`/support/feedback/${id}/read`)
    return data
  },

  async upload(file: File, scope: 'feedback' | 'chat' = 'feedback') {
    const form = new FormData()
    form.append('file', file)
    form.append('scope', scope)
    const { data } = await apiClient.post<UploadResult>('/support/upload', form, {
      headers: { 'Content-Type': 'multipart/form-data' }
    })
    return data
  },

  async getAgentStatus() {
    const { data } = await apiClient.get<AgentStatus>('/support/agent-status')
    return data
  },

  async getFaq(locale: string) {
    const { data } = await apiClient.get<{ items: FaqItem[] }>('/support/faq', { params: { locale } })
    return data.items
  }
}

export default supportAPI
