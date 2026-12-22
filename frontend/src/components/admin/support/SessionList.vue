<template>
  <div class="flex-1 min-h-0 flex flex-col">
    <!-- Filter tabs -->
    <div class="flex-shrink-0 px-3 py-2 border-b border-slate-200 dark:border-dark-800 flex gap-1">
      <button
        v-for="opt in filters"
        :key="opt.value"
        type="button"
        class="px-2.5 py-1 text-xs rounded-md font-medium transition flex items-center gap-1"
        :class="store.filter === opt.value
          ? 'bg-primary-500 text-white'
          : 'text-slate-500 hover:bg-slate-100 dark:text-dark-300 dark:hover:bg-dark-800'"
        @click="store.filter = opt.value"
      >
        {{ opt.label }}
        <span
          v-if="opt.count > 0"
          class="ml-0.5 px-1 rounded-full text-[10px]"
          :class="store.filter === opt.value ? 'bg-white/25' : 'bg-slate-200 dark:bg-dark-700'"
        >
          {{ opt.count }}
        </span>
      </button>
    </div>

    <!-- List -->
    <div class="flex-1 overflow-y-auto">
      <div v-if="store.loadingList && store.sessions.length === 0" class="p-8 text-center text-slate-400 text-sm">
        <LoadingSpinner size="sm" class="inline-block mr-2" />{{ t('common.loading') }}
      </div>
      <div v-else-if="store.filteredSessions.length === 0" class="p-8 text-center text-slate-400 text-sm">
        📭 {{ t('admin.support.chat.noSessions') }}
      </div>
      <button
        v-for="s in store.filteredSessions"
        :key="s.session_id"
        type="button"
        class="block w-full text-left px-3 py-2.5 border-b border-slate-100 dark:border-dark-800 transition"
        :class="store.currentSessionId === s.session_id
          ? 'bg-primary-50 dark:bg-primary-900/20 ring-1 ring-primary-400/30'
          : 'hover:bg-slate-50 dark:hover:bg-dark-800/60'"
        @click="store.selectSession(s.session_id)"
      >
        <div class="flex items-start justify-between gap-2">
          <div class="min-w-0 flex-1">
            <div class="flex items-center gap-1.5">
              <span
                class="h-2 w-2 rounded-full flex-shrink-0"
                :class="s.state === 'waiting' ? 'bg-amber-500 animate-pulse' : 'bg-green-500'"
              ></span>
              <p class="text-sm font-medium text-slate-800 dark:text-dark-100 truncate">
                {{ s.user_display || s.user_email }}
              </p>
              <span
                v-if="s.unread_staff > 0"
                class="ml-auto h-4 min-w-[1rem] px-1 text-[10px] bg-red-500 text-white rounded-full grid place-items-center font-bold"
              >
                {{ s.unread_staff > 99 ? '99+' : s.unread_staff }}
              </span>
            </div>
            <p class="text-xs text-slate-500 dark:text-dark-400 truncate mt-0.5">
              {{ s.last_message_preview || t('admin.support.chat.noMessage') }}
            </p>
            <div class="flex items-center gap-2 mt-1 text-[10px] text-slate-400">
              <span
                v-if="s.state === 'waiting'"
                class="text-amber-600 dark:text-amber-400 font-medium"
              >
                {{ t('admin.support.chat.waiting', { s: s.wait_seconds }) }}
              </span>
              <span v-else>{{ relTime(s.last_message_at) }}</span>
              <span v-if="s.assignee_name" class="truncate">· {{ s.assignee_name }}</span>
            </div>
          </div>
        </div>
      </button>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAuthStore } from '@/stores/auth'
import { useAdminSupportChatStore } from '@/stores/adminSupportChat'
import LoadingSpinner from '@/components/common/LoadingSpinner.vue'

const { t } = useI18n()
const store = useAdminSupportChatStore()

const filters = computed<{ value: 'all' | 'waiting' | 'mine'; label: string; count: number }[]>(() => [
  { value: 'all', label: t('admin.support.chat.filters.all'), count: store.counts.all },
  { value: 'waiting', label: t('admin.support.chat.filters.waiting'), count: store.counts.waiting },
  { value: 'mine', label: t('admin.support.chat.filters.mine'), count: store.sessions.filter((s) => s.assignee_id === useAuthStore().user?.id).length }
])

function relTime(iso: string) {
  if (!iso) return ''
  const diff = (Date.now() - new Date(iso).getTime()) / 1000
  if (diff < 60) return `${Math.floor(diff)}s`
  if (diff < 3600) return `${Math.floor(diff / 60)}m`
  if (diff < 86400) return `${Math.floor(diff / 3600)}h`
  return new Date(iso).toLocaleDateString()
}
</script>
