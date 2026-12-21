<template>
  <div class="flex-1 min-h-0 flex flex-col">
    <!-- Sub-header -->
    <div class="flex-shrink-0 px-4 sm:px-5 py-2.5 border-b border-slate-200 dark:border-dark-800 flex items-center justify-between">
      <button
        type="button"
        class="flex items-center gap-1 text-sm text-slate-500 dark:text-dark-400 hover:text-primary-600"
        @click="$emit('back')"
      >
        <Icon name="chevronLeft" size="sm" />
        {{ t('common.back') }}
      </button>
      <span class="text-xs text-slate-400">{{ t('support.feedback.historyTitle') }}</span>
      <button
        type="button"
        class="text-slate-400 hover:text-primary-600"
        :aria-label="t('common.refresh')"
        @click="refresh"
      >
        <Icon name="refresh" size="sm" />
      </button>
    </div>

    <!-- List -->
    <div class="flex-1 overflow-y-auto p-3 sm:p-4 space-y-2">
      <template v-if="supportStore.feedbackLoading && items.length === 0">
        <div v-for="i in 3" :key="i" class="animate-pulse p-3 rounded-lg bg-slate-100 dark:bg-dark-800 h-20"></div>
      </template>
      <template v-else-if="items.length === 0">
        <div class="h-full min-h-[200px] grid place-items-center text-center text-sm text-slate-400 py-10">
          <div>
            <div class="text-4xl mb-2">📭</div>
            {{ t('support.feedback.empty') }}
          </div>
        </div>
      </template>
      <template v-else>
        <button
          v-for="item in items"
          :key="item.id"
          type="button"
          class="block w-full text-left p-3 rounded-lg border border-slate-200 dark:border-dark-800
                 hover:border-primary-400 hover:bg-primary-50/50 dark:hover:bg-primary-900/10 transition"
          :class="item.unread_reply ? 'ring-1 ring-primary-400/40' : ''"
          @click="openDetail(item.id)"
        >
          <div class="flex items-start justify-between gap-2">
            <div class="min-w-0 flex-1">
              <div class="flex items-center gap-1.5">
                <span class="text-xs">{{ typeIcon(item.type) }}</span>
                <h4 class="text-sm font-medium truncate">{{ item.title }}</h4>
              </div>
              <p class="text-[11px] text-slate-400 mt-0.5">{{ formatDate(item.updated_at) }}</p>
            </div>
            <div class="flex-shrink-0 flex flex-col items-end gap-1">
              <span
                class="px-1.5 py-0.5 text-[10px] font-medium rounded"
                :class="statusClass(item.status)"
              >
                {{ t(`support.feedback.status.${item.status}`) }}
              </span>
              <span v-if="item.unread_reply" class="h-2 w-2 rounded-full bg-red-500"></span>
            </div>
          </div>
        </button>
      </template>
    </div>

    <!-- Detail modal -->
    <div
      v-if="detail"
      class="absolute inset-0 bg-white dark:bg-dark-900 flex flex-col animate-in"
    >
      <div class="flex-shrink-0 px-4 py-3 border-b border-slate-200 dark:border-dark-800 flex items-center justify-between">
        <button type="button" class="flex items-center gap-1 text-sm text-slate-500 hover:text-primary-600" @click="detail = null">
          <Icon name="chevronLeft" size="sm" />
          {{ t('common.back') }}
        </button>
        <span class="text-xs text-slate-400">#{{ detail.id }}</span>
      </div>
      <div class="flex-1 overflow-y-auto p-4 space-y-4">
        <div>
          <div class="flex items-center gap-2 mb-1">
            <span>{{ typeIcon(detail.type) }}</span>
            <h3 class="text-sm font-semibold">{{ detail.title }}</h3>
          </div>
          <p class="text-xs text-slate-400">{{ formatDate(detail.created_at) }}</p>
        </div>
        <p class="text-sm whitespace-pre-wrap text-slate-700 dark:text-dark-200">{{ detail.content }}</p>
        <div v-if="detail.attachments?.length" class="grid grid-cols-3 gap-2">
          <a
            v-for="url in detail.attachments"
            :key="url"
            :href="url"
            target="_blank"
            rel="noopener"
            class="aspect-square rounded-lg overflow-hidden ring-1 ring-slate-200 dark:ring-dark-700 bg-slate-100 dark:bg-dark-800"
          >
            <img :src="url" class="w-full h-full object-cover" />
          </a>
        </div>
        <!-- Replies -->
        <div v-if="detail.replies?.length" class="space-y-3 pt-2 border-t border-slate-100 dark:border-dark-800">
          <h4 class="text-xs font-medium text-slate-500">{{ t('support.feedback.replies') }}</h4>
          <div v-for="r in detail.replies" :key="r.id" class="p-3 rounded-lg bg-primary-50 dark:bg-primary-900/20">
            <div class="flex items-center justify-between mb-1">
              <span class="text-xs font-semibold text-primary-700 dark:text-primary-300">
                {{ r.staff_name ?? t('support.feedback.staff') }}
              </span>
              <span class="text-[10px] text-slate-400">{{ formatDate(r.created_at) }}</span>
            </div>
            <p class="text-sm whitespace-pre-wrap text-slate-700 dark:text-dark-100">{{ r.content }}</p>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { supportAPI, type FeedbackDetail, type FeedbackListItem, type FeedbackStatus, type FeedbackType } from '@/api/support'
import { useSupportStore } from '@/stores/support'
import Icon from '@/components/icons/Icon.vue'

defineEmits<{ (e: 'back'): void }>()

const { t } = useI18n()
const supportStore = useSupportStore()

const items = computed(() => supportStore.myFeedback)
const detail = ref<FeedbackDetail | null>(null)

onMounted(() => refresh())

async function refresh() {
  await supportStore.refreshMyFeedback()
}

async function openDetail(id: number) {
  try {
    detail.value = await supportAPI.getFeedback(id)
    const item = items.value.find((it: FeedbackListItem) => it.id === id)
    if (item?.unread_reply) {
      await supportAPI.markFeedbackRead(id)
      supportStore.markFeedbackLocallyRead(id)
    }
  } catch {
    // noop — the Toast layer handles errors globally if configured
  }
}

function typeIcon(type: FeedbackType) {
  return { bug: '🐛', feature: '💡', performance: '⚡', other: '❓' }[type]
}

function statusClass(status: FeedbackStatus) {
  const map: Record<FeedbackStatus, string> = {
    pending: 'bg-slate-100 text-slate-600 dark:bg-dark-800 dark:text-dark-300',
    processing: 'bg-amber-100 text-amber-700 dark:bg-amber-900/30 dark:text-amber-300',
    replied: 'bg-primary-100 text-primary-700 dark:bg-primary-900/30 dark:text-primary-300',
    closed: 'bg-slate-100 text-slate-500 dark:bg-dark-800 dark:text-dark-400'
  }
  return map[status]
}

function formatDate(iso: string) {
  const d = new Date(iso)
  const now = new Date()
  const diffMin = (now.getTime() - d.getTime()) / 60000
  if (diffMin < 1) return t('common.justNow')
  if (diffMin < 60) return t('support.feedback.minsAgo', { n: Math.floor(diffMin) })
  if (diffMin < 1440) return t('support.feedback.hoursAgo', { n: Math.floor(diffMin / 60) })
  return d.toLocaleString()
}
</script>
