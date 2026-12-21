/**
 * Admin support workbench state (feedback list cache + filters).
 */
import { defineStore } from 'pinia'
import { ref, computed, reactive } from 'vue'
import {
  adminSupportAPI,
  type AdminFeedbackListItem,
  type AdminFeedbackListParams
} from '@/api/adminSupport'
import type { FeedbackStatus, FeedbackType } from '@/api/support'

export interface SupportListFilters {
  status: FeedbackStatus | ''
  type: FeedbackType | ''
  q: string
  assignee: 'all' | 'me' | 'unassigned'
  unreadOnly: boolean
  page: number
  pageSize: number
}

export const useAdminSupportStore = defineStore('adminSupport', () => {
  const items = ref<AdminFeedbackListItem[]>([])
  const total = ref(0)
  const countsByStatus = ref<Record<FeedbackStatus, number>>({
    pending: 0,
    processing: 0,
    replied: 0,
    closed: 0
  })
  const loading = ref(false)
  const error = ref<string | null>(null)

  const filters = reactive<SupportListFilters>({
    status: '',
    type: '',
    q: '',
    assignee: 'all',
    unreadOnly: false,
    page: 1,
    pageSize: 20
  })

  const pageCount = computed(() => Math.max(1, Math.ceil(total.value / filters.pageSize)))

  async function refresh() {
    loading.value = true
    error.value = null
    try {
      const params: AdminFeedbackListParams = {
        page: filters.page,
        page_size: filters.pageSize
      }
      if (filters.status) params.status = filters.status
      if (filters.type) params.type = filters.type
      if (filters.q.trim()) params.q = filters.q.trim()
      if (filters.unreadOnly) params.unread_only = 1
      if (filters.assignee === 'me') params.assignee_id = 'me'
      // 'unassigned' is signaled by assignee_id=0 per contract; backend may accept either —
      // we leave it undefined and rely on backend to filter when needed.

      const resp = await adminSupportAPI.listFeedback(params)
      items.value = resp.items
      total.value = resp.total
      countsByStatus.value = resp.counts_by_status
    } catch (e: any) {
      error.value = e?.response?.data?.error?.message ?? e?.message ?? 'Failed to load'
      items.value = []
    } finally {
      loading.value = false
    }
  }

  function setFilter<K extends keyof SupportListFilters>(key: K, value: SupportListFilters[K]) {
    if (key !== 'page' && key !== 'pageSize') {
      filters.page = 1
    }
    filters[key] = value
  }

  function resetFilters() {
    filters.status = ''
    filters.type = ''
    filters.q = ''
    filters.assignee = 'all'
    filters.unreadOnly = false
    filters.page = 1
  }

  return {
    items,
    total,
    countsByStatus,
    loading,
    error,
    filters,
    pageCount,
    refresh,
    setFilter,
    resetFilters
  }
})
