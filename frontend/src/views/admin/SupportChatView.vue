<template>
  <div class="h-[calc(100vh-4rem)] flex flex-col">
    <!-- Header -->
    <div class="flex-shrink-0 px-4 py-3 border-b border-slate-200 dark:border-dark-800 bg-white dark:bg-dark-900 flex items-center justify-between">
      <div class="flex items-center gap-2 min-w-0">
        <RouterLink
          to="/admin/support/feedback"
          class="text-sm text-slate-500 hover:text-primary-600 flex items-center gap-1"
        >
          <Icon name="chevronLeft" size="sm" />
          {{ t('admin.support.chat.backToTicket') }}
        </RouterLink>
        <span class="text-slate-300 dark:text-dark-600">·</span>
        <h1 class="text-base font-semibold text-slate-800 dark:text-dark-100">
          {{ t('admin.support.chat.title') }}
        </h1>
      </div>
      <div class="flex items-center gap-3 text-xs">
        <!-- Connection status -->
        <span
          class="flex items-center gap-1"
          :class="connectionClass"
        >
          <span class="h-2 w-2 rounded-full" :class="connectionDotClass"></span>
          {{ connectionLabel }}
        </span>
        <span class="text-slate-400">
          {{ t('admin.support.chat.statsSummary', { waiting: chatStore.counts.waiting, active: chatStore.counts.active }) }}
        </span>
        <button type="button" class="btn btn-ghost btn-sm" @click="chatStore.refreshList()" :disabled="chatStore.loadingList">
          <Icon name="refresh" size="sm" />
          {{ t('common.refresh') }}
        </button>
      </div>
    </div>

    <!-- Two columns -->
    <div class="flex-1 min-h-0 flex overflow-hidden">
      <aside class="w-80 flex-shrink-0 border-r border-slate-200 dark:border-dark-800 bg-white dark:bg-dark-900 flex flex-col">
        <SessionList />
      </aside>
      <main class="flex-1 min-w-0 flex flex-col bg-slate-50 dark:bg-dark-950">
        <ChatPanel
          :send-fn="sendMessage"
          :typing-fn="notifyTyping"
          :connected="isConnected"
          @transfer="openTransfer"
        />
      </main>
    </div>

    <!-- Transfer dialog -->
    <TransferDialog
      :show="transferOpen"
      :session-id="transferSessionId"
      @close="transferOpen = false"
      @submit="onTransferSubmit"
    />
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAdminSupportChatStore } from '@/stores/adminSupportChat'
import { useAppStore } from '@/stores/app'
import { useStaffChat } from '@/composables/useStaffChat'
import SessionList from '@/components/admin/support/SessionList.vue'
import ChatPanel from '@/components/admin/support/ChatPanel.vue'
import TransferDialog from '@/components/admin/support/TransferDialog.vue'
import Icon from '@/components/icons/Icon.vue'

const { t } = useI18n()
const chatStore = useAdminSupportChatStore()
const appStore = useAppStore()

const chat = useStaffChat({
  onSessionWaiting(session) {
    chatStore.upsertSession(session)
  },
  onSessionClaimed(sessionId, by) {
    const s = chatStore.sessions.find((x) => x.session_id === sessionId)
    if (s) {
      s.assignee_id = by.staff_id
      s.assignee_name = by.name
      s.state = 'active'
    }
  },
  onSessionClosed(sessionId) {
    chatStore.removeSession(sessionId)
  },
  onMessage(msg) {
    chatStore.appendMessage(msg)
  },
  onTyping(sessionId, typing) {
    chatStore.setTyping(sessionId, typing)
  },
  onError(_code, message) {
    if (message) appStore.showToast('error', message)
  }
})

const isConnected = computed(() => chat.isConnected.value)

const connectionLabel = computed(() => {
  switch (chat.status.value) {
    case 'open':
      return t('admin.support.chat.wsOnline')
    case 'connecting':
      return t('admin.support.chat.wsConnecting')
    case 'closed':
    case 'error':
      return t('admin.support.chat.wsOffline')
    default:
      return ''
  }
})

const connectionDotClass = computed(() => {
  switch (chat.status.value) {
    case 'open':
      return 'bg-green-500'
    case 'connecting':
      return 'bg-amber-500 animate-pulse'
    default:
      return 'bg-red-500'
  }
})

const connectionClass = computed(() => {
  switch (chat.status.value) {
    case 'open':
      return 'text-green-600 dark:text-green-400'
    case 'connecting':
      return 'text-amber-600 dark:text-amber-400'
    default:
      return 'text-red-600 dark:text-red-400'
  }
})

function sendMessage(sessionId: string, content: string) {
  return chat.sendMessage(sessionId, content)
}

function notifyTyping(sessionId: string, typing: boolean) {
  chat.notifyTyping(sessionId, typing)
}

// Transfer dialog
const transferOpen = ref(false)
const transferSessionId = ref<string | null>(null)
function openTransfer(sessionId: string) {
  transferSessionId.value = sessionId
  transferOpen.value = true
}
async function onTransferSubmit(toStaffId: number) {
  if (!transferSessionId.value) return
  try {
    await chatStore.transfer(transferSessionId.value, toStaffId)
    appStore.showToast('success', t('admin.support.chat.transferred'))
  } catch (e: any) {
    appStore.showToast('error', e?.response?.data?.error?.message ?? t('admin.support.chat.transferFailed'))
  } finally {
    transferOpen.value = false
    transferSessionId.value = null
  }
}

// 重连后补拉断线期间的会话和消息
watch(
  () => chat.status.value,
  async (value, previous) => {
    if (value !== 'open' || previous === 'idle') return
    await chatStore.refreshList()
    if (chatStore.currentSessionId) await chatStore.selectSession(chatStore.currentSessionId)
  }
)

onMounted(async () => {
  await chatStore.refreshList()
  chat.connect()
})

onBeforeUnmount(() => {
  chat.disconnect()
  chatStore.clear()
})
</script>
