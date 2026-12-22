/**
 * Support store — UI state for the floating support widget (panel open state,
 * active tab, unread counters, agent status cache).
 */
import { defineStore } from 'pinia'
import { ref, computed } from 'vue'
import { supportAPI, type AgentStatus, type FeedbackListItem } from '@/api/support'

export type SupportTab = 'feedback' | 'chat'

export const useSupportStore = defineStore('support', () => {
  const open = ref(false)
  const activeTab = ref<SupportTab>('feedback')
  const agentStatus = ref<AgentStatus | null>(null)
  const myFeedback = ref<FeedbackListItem[]>([])
  const feedbackLoading = ref(false)
  const unreadFeedbackReplies = computed(() => myFeedback.value.filter((it) => it.unread_reply).length)

  // unread chat messages (set externally by useSupportChat when panel is closed)
  const unreadChat = ref(0)
  const totalUnread = computed(() => unreadFeedbackReplies.value + unreadChat.value)

  function openPanel(tab?: SupportTab) {
    if (tab) activeTab.value = tab
    open.value = true
  }

  function closePanel() {
    open.value = false
  }

  function togglePanel() {
    open.value = !open.value
  }

  function setTab(tab: SupportTab) {
    activeTab.value = tab
  }

  async function refreshAgentStatus() {
    try {
      agentStatus.value = await supportAPI.getAgentStatus()
    } catch {
      // silent — widget still works offline
    }
  }

  async function refreshMyFeedback() {
    feedbackLoading.value = true
    try {
      const resp = await supportAPI.listMyFeedback({ page: 1, page_size: 20 })
      myFeedback.value = resp.items
    } catch {
      myFeedback.value = []
    } finally {
      feedbackLoading.value = false
    }
  }

  function markFeedbackLocallyRead(id: number) {
    const item = myFeedback.value.find((it) => it.id === id)
    if (item) item.unread_reply = false
  }

  return {
    open,
    activeTab,
    agentStatus,
    myFeedback,
    feedbackLoading,
    unreadFeedbackReplies,
    unreadChat,
    totalUnread,
    openPanel,
    closePanel,
    togglePanel,
    setTab,
    refreshAgentStatus,
    refreshMyFeedback,
    markFeedbackLocallyRead
  }
})
