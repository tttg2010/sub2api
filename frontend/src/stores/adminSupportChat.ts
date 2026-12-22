/**
 * Staff chat workbench state: sessions, current session, messages.
 */
import { defineStore } from 'pinia'
import { useAuthStore } from './auth'
import { ref, computed } from 'vue'
import {
  staffSupportAPI,
  type StaffChatMessage,
  type StaffSessionDetail,
  type StaffSessionSummary,
  type SessionState
} from '@/api/staffSupport'

export type FilterState = 'waiting' | 'mine' | 'all'

export const useAdminSupportChatStore = defineStore('adminSupportChat', () => {
  const sessions = ref<StaffSessionSummary[]>([])
  const currentSessionId = ref<string | null>(null)
  const currentDetail = ref<StaffSessionDetail | null>(null)

  const loadingList = ref(false)
  const loadingDetail = ref(false)
  const error = ref<string | null>(null)
  const typingByUser = ref<Record<string, boolean>>({})

  const filter = ref<FilterState>('all')

  const filteredSessions = computed(() => {
    const list = sessions.value
    switch (filter.value) {
      case 'waiting':
        return list.filter((s) => s.state === 'waiting')
      case 'mine':
        return list.filter((s) => s.assignee_id === useAuthStore().user?.id)
      default:
        return list
    }
  })

  const counts = computed(() => ({
    all: sessions.value.length,
    waiting: sessions.value.filter((s) => s.state === 'waiting').length,
    active: sessions.value.filter((s) => s.state === 'active').length
  }))

  function upsertSession(s: StaffSessionSummary) {
    const i = sessions.value.findIndex((x) => x.session_id === s.session_id)
    if (i === -1) sessions.value.unshift(s)
    else sessions.value[i] = { ...sessions.value[i], ...s }
  }

  function removeSession(sessionId: string) {
    sessions.value = sessions.value.filter((s) => s.session_id !== sessionId)
    if (currentSessionId.value === sessionId) {
      currentSessionId.value = null
      currentDetail.value = null
    }
  }

  function setTyping(sessionId: string, typing: boolean) {
    typingByUser.value = { ...typingByUser.value, [sessionId]: typing }
  }

  async function refreshList(state: SessionState | 'all' = 'all') {
    loadingList.value = true
    error.value = null
    try {
      sessions.value = await staffSupportAPI.listSessions({ state })
    } catch (e: any) {
      error.value = e?.response?.data?.error?.message ?? e?.message ?? 'Failed to load sessions'
      sessions.value = []
    } finally {
      loadingList.value = false
    }
  }

  async function selectSession(sessionId: string) {
    currentSessionId.value = sessionId
    loadingDetail.value = true
    try {
      currentDetail.value = await staffSupportAPI.getSession(sessionId)
      // When opening, reset unread counter locally.
      const s = sessions.value.find((x) => x.session_id === sessionId)
      if (s) s.unread_staff = 0
    } catch (e: any) {
      error.value = e?.response?.data?.error?.message ?? e?.message ?? 'Failed to load session'
    } finally {
      loadingDetail.value = false
    }
  }

  function appendMessage(msg: StaffChatMessage) {
    // Update preview on the session summary.
    const s = sessions.value.find((x) => x.session_id === msg.session_id)
    if (s) {
      s.last_message_preview = msg.content.slice(0, 80)
      s.last_message_at = msg.ts
      if (currentSessionId.value !== msg.session_id && msg.from === 'user') {
        s.unread_staff = (s.unread_staff ?? 0) + 1
      }
    }
    // Append to current detail if this is the open session.
    if (currentDetail.value && currentDetail.value.session_id === msg.session_id) {
      currentDetail.value = {
        ...currentDetail.value,
        messages: [...currentDetail.value.messages, msg]
      }
    }
  }

  async function claim(sessionId: string) {
    const updated = await staffSupportAPI.claim(sessionId)
    upsertSession(updated)
  }

  async function transfer(sessionId: string, toStaffId: number) {
    const updated = await staffSupportAPI.transfer(sessionId, toStaffId)
    upsertSession(updated)
  }

  async function close(sessionId: string, reason: string = 'resolved') {
    await staffSupportAPI.close(sessionId, reason)
    removeSession(sessionId)
  }

  function clear() {
    sessions.value = []
    currentSessionId.value = null
    currentDetail.value = null
    typingByUser.value = {}
    error.value = null
  }

  return {
    sessions,
    currentSessionId,
    currentDetail,
    loadingList,
    loadingDetail,
    error,
    typingByUser,
    filter,
    filteredSessions,
    counts,
    refreshList,
    selectSession,
    appendMessage,
    upsertSession,
    removeSession,
    setTyping,
    claim,
    transfer,
    close,
    clear
  }
})
