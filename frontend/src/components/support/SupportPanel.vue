<template>
  <!-- Header -->
  <div class="flex-shrink-0 px-4 sm:px-5 py-4 bg-gradient-to-r from-primary-500 to-primary-600 text-white">
    <div class="flex items-center justify-between">
      <div class="flex items-center gap-3 min-w-0">
        <div v-if="activeTab === 'chat'" class="relative flex-shrink-0">
          <div class="h-9 w-9 rounded-full bg-white/20 grid place-items-center text-sm font-semibold">
            {{ agentInitial }}
          </div>
          <span
            class="absolute bottom-0 right-0 h-2.5 w-2.5 rounded-full ring-2 ring-primary-600"
            :class="agentOnline ? 'bg-green-400' : 'bg-slate-300'"
          ></span>
        </div>
        <div class="min-w-0">
          <h3 class="font-semibold text-sm sm:text-base truncate">
            {{ activeTab === 'chat' ? agentName : t('support.title') }}
          </h3>
          <p class="text-xs text-primary-100 truncate">
            {{ subtitle }}
          </p>
        </div>
      </div>
      <button
        type="button"
        class="flex-shrink-0 h-8 w-8 rounded-lg hover:bg-white/20 grid place-items-center transition"
        :aria-label="t('common.close')"
        @click="supportStore.closePanel()"
      >
        <Icon name="x" size="sm" />
      </button>
    </div>

    <!-- Tabs -->
    <div class="flex gap-1 mt-4 bg-white/15 p-1 rounded-lg">
      <button
        type="button"
        class="flex-1 py-1.5 text-sm font-medium rounded-md transition"
        :class="activeTab === 'feedback'
          ? 'bg-white text-primary-700'
          : 'text-white/80 hover:text-white'"
        @click="supportStore.setTab('feedback')"
      >
        {{ t('support.tabs.feedback') }}
      </button>
      <button
        type="button"
        class="flex-1 py-1.5 text-sm font-medium rounded-md transition"
        :class="activeTab === 'chat'
          ? 'bg-white text-primary-700'
          : 'text-white/80 hover:text-white'"
        @click="supportStore.setTab('chat')"
      >
        {{ t('support.tabs.chat') }}
      </button>
    </div>
  </div>

  <!-- Body -->
  <div class="flex-1 min-h-0 flex flex-col">
    <KeepAlive>
      <component :is="activeView" />
    </KeepAlive>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { useSupportStore } from '@/stores/support'
import Icon from '@/components/icons/Icon.vue'
import FeedbackView from './FeedbackView.vue'
import ChatView from './ChatView.vue'

const { t } = useI18n()
const supportStore = useSupportStore()

const activeTab = computed(() => supportStore.activeTab)
const activeView = computed(() => (activeTab.value === 'chat' ? ChatView : FeedbackView))

const agentName = computed(() => supportStore.agentStatus?.online ? t('support.chat.title') : t('support.chat.offlineTitle'))
const agentInitial = computed(() => (agentName.value || 'S').charAt(0).toUpperCase())
const agentOnline = computed(() => supportStore.agentStatus?.online ?? false)

const subtitle = computed(() => {
  if (activeTab.value === 'chat') {
    if (!supportStore.agentStatus) return t('support.chat.connecting')
    return supportStore.agentStatus.online
      ? t('support.chat.online', { n: supportStore.agentStatus.avg_wait_minutes })
      : t('support.chat.offline', { hours: supportStore.agentStatus.business_hours })
  }
  return t('support.feedback.subtitle')
})
</script>
