<template>
  <div class="p-4 sm:p-6 max-w-7xl mx-auto">
    <!-- Header -->
    <div class="flex flex-wrap items-center justify-between gap-3 mb-5">
      <div>
        <h1 class="text-xl font-semibold text-slate-900 dark:text-white">
          {{ t('admin.support.feedback.title') }}
        </h1>
        <p class="text-sm text-slate-500 dark:text-dark-400 mt-0.5">
          {{ t('admin.support.feedback.description') }}
        </p>
      </div>
      <button
        type="button"
        class="btn btn-ghost"
        :disabled="store.loading"
        @click="store.refresh()"
      >
        <Icon name="refresh" size="sm" />
        {{ t('common.refresh') }}
      </button>
    </div>

    <!-- Status stat cards (click to filter) -->
    <div class="grid grid-cols-2 sm:grid-cols-4 gap-3 mb-4">
      <button
        v-for="s in statusCards"
        :key="s.value"
        type="button"
        class="rounded-xl border p-3 text-left transition"
        :class="store.filters.status === s.value
          ? 'border-primary-500 bg-primary-50/70 dark:bg-primary-900/20 ring-1 ring-primary-400/40'
          : 'border-slate-200 dark:border-dark-700 hover:border-primary-400 bg-white dark:bg-dark-900'"
        @click="toggleStatus(s.value)"
      >
        <p class="text-xs text-slate-500 dark:text-dark-400">{{ s.label }}</p>
        <p class="text-2xl font-semibold mt-0.5 text-slate-900 dark:text-white">
          {{ store.countsByStatus[s.value] ?? 0 }}
        </p>
      </button>
    </div>

    <!-- Filter bar -->
    <div class="rounded-xl border border-slate-200 dark:border-dark-700 bg-white dark:bg-dark-900 p-3 mb-3 flex flex-wrap items-center gap-2">
      <div class="relative flex-1 min-w-[220px]">
        <input
          v-model="qLocal"
          type="text"
          class="input w-full pl-9"
          :placeholder="t('admin.support.feedback.searchPlaceholder')"
          @keyup.enter="applySearch"
        />
        <Icon name="search" size="sm" class="absolute left-3 top-1/2 -translate-y-1/2 text-slate-400" />
      </div>

      <select
        class="input"
        :value="store.filters.type"
        @change="store.setFilter('type', ($event.target as HTMLSelectElement).value as any)"
      >
        <option value="">{{ t('admin.support.feedback.anyType') }}</option>
        <option value="bug">🐛 {{ t('support.feedback.types.bug') }}</option>
        <option value="feature">💡 {{ t('support.feedback.types.feature') }}</option>
        <option value="performance">⚡ {{ t('support.feedback.types.performance') }}</option>
        <option value="other">❓ {{ t('support.feedback.types.other') }}</option>
      </select>

      <select
        class="input"
        :value="store.filters.assignee"
        @change="store.setFilter('assignee', ($event.target as HTMLSelectElement).value as any)"
      >
        <option value="all">{{ t('admin.support.feedback.anyAssignee') }}</option>
        <option value="me">{{ t('admin.support.feedback.assignedMe') }}</option>
        <option value="unassigned">{{ t('admin.support.feedback.unassigned') }}</option>
      </select>

      <label class="flex items-center gap-1.5 text-sm text-slate-600 dark:text-dark-300 cursor-pointer select-none px-2">
        <input
          type="checkbox"
          :checked="store.filters.unreadOnly"
          class="h-4 w-4 rounded border-slate-300 text-primary-500 focus:ring-primary-500"
          @change="store.setFilter('unreadOnly', ($event.target as HTMLInputElement).checked)"
        />
        {{ t('admin.support.feedback.unreadOnly') }}
      </label>

      <button type="button" class="btn btn-ghost" @click="reset">
        {{ t('common.reset') }}
      </button>
    </div>

    <!-- Table -->
    <div class="rounded-xl border border-slate-200 dark:border-dark-700 bg-white dark:bg-dark-900 overflow-hidden">
      <div v-if="store.loading && store.items.length === 0" class="p-10 text-center text-slate-400 text-sm">
        <LoadingSpinner size="sm" class="inline-block mr-2" /> {{ t('common.loading') }}
      </div>
      <div v-else-if="store.error" class="p-10 text-center text-red-600 text-sm">
        {{ store.error }}
      </div>
      <div v-else-if="store.items.length === 0" class="p-10 text-center text-slate-400 text-sm">
        📭 {{ t('admin.support.feedback.empty') }}
      </div>
      <table v-else class="w-full text-sm">
        <thead class="bg-slate-50 dark:bg-dark-800 text-slate-500 dark:text-dark-400">
          <tr class="text-left">
            <th class="px-3 py-2 w-16">#</th>
            <th class="px-3 py-2">{{ t('admin.support.feedback.col.title') }}</th>
            <th class="px-3 py-2 w-28">{{ t('admin.support.feedback.col.type') }}</th>
            <th class="px-3 py-2 w-28">{{ t('admin.support.feedback.col.status') }}</th>
            <th class="px-3 py-2 w-40">{{ t('admin.support.feedback.col.user') }}</th>
            <th class="px-3 py-2 w-32">{{ t('admin.support.feedback.col.assignee') }}</th>
            <th class="px-3 py-2 w-36">{{ t('admin.support.feedback.col.updated') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr
            v-for="it in store.items"
            :key="it.id"
            class="border-t border-slate-100 dark:border-dark-800 hover:bg-slate-50 dark:hover:bg-dark-800/60 cursor-pointer"
            @click="openDetail(it.id)"
          >
            <td class="px-3 py-2 text-slate-500 font-mono text-xs">#{{ it.id }}</td>
            <td class="px-3 py-2">
              <div class="flex items-center gap-2 min-w-0">
                <span v-if="it.has_new_user_reply" class="h-2 w-2 rounded-full bg-red-500 flex-shrink-0" :title="t('admin.support.feedback.hasNewReply')"></span>
                <span class="truncate font-medium text-slate-800 dark:text-dark-100">{{ it.title }}</span>
              </div>
            </td>
            <td class="px-3 py-2"><span class="text-xs">{{ typeIcon(it.type) }} {{ t('support.feedback.types.' + it.type) }}</span></td>
            <td class="px-3 py-2">
              <span :class="['badge', statusBadge(it.status)]">
                {{ t('support.feedback.status.' + it.status) }}
              </span>
            </td>
            <td class="px-3 py-2">
              <div class="min-w-0">
                <p class="truncate text-slate-700 dark:text-dark-200">{{ it.user_display || it.user_email }}</p>
                <p class="truncate text-xs text-slate-400">{{ it.user_email }}</p>
              </div>
            </td>
            <td class="px-3 py-2 text-slate-600 dark:text-dark-300">
              {{ it.assignee_name || '—' }}
            </td>
            <td class="px-3 py-2 text-xs text-slate-500 dark:text-dark-400">
              {{ formatDate(it.updated_at) }}
            </td>
          </tr>
        </tbody>
      </table>

      <!-- Pagination -->
      <div v-if="store.items.length > 0" class="flex items-center justify-between px-3 py-2 border-t border-slate-100 dark:border-dark-800 text-sm text-slate-500">
        <span>
          {{ t('admin.support.feedback.pageInfo', { total: store.total, page: store.filters.page, pages: store.pageCount }) }}
        </span>
        <div class="flex items-center gap-1">
          <button
            type="button"
            class="btn btn-ghost btn-sm"
            :disabled="store.filters.page <= 1"
            @click="goPage(store.filters.page - 1)"
          >
            <Icon name="chevronLeft" size="sm" />
          </button>
          <button
            type="button"
            class="btn btn-ghost btn-sm"
            :disabled="store.filters.page >= store.pageCount"
            @click="goPage(store.filters.page + 1)"
          >
            <Icon name="chevronRight" size="sm" />
          </button>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { useAdminSupportStore } from '@/stores/adminSupport'
import type { FeedbackStatus, FeedbackType } from '@/api/support'
import Icon from '@/components/icons/Icon.vue'
import LoadingSpinner from '@/components/common/LoadingSpinner.vue'

const { t } = useI18n()
const router = useRouter()
const store = useAdminSupportStore()

const qLocal = ref(store.filters.q)

const statusCards = computed<{ value: FeedbackStatus; label: string }[]>(() => [
  { value: 'pending', label: t('support.feedback.status.pending') },
  { value: 'processing', label: t('support.feedback.status.processing') },
  { value: 'replied', label: t('support.feedback.status.replied') },
  { value: 'closed', label: t('support.feedback.status.closed') }
])

function toggleStatus(value: FeedbackStatus) {
  const next = store.filters.status === value ? '' : value
  store.setFilter('status', next as FeedbackStatus | '')
}

function applySearch() {
  store.setFilter('q', qLocal.value)
}

function reset() {
  qLocal.value = ''
  store.resetFilters()
}

function goPage(page: number) {
  if (page < 1 || page > store.pageCount) return
  store.setFilter('page', page)
}

function openDetail(id: number) {
  router.push({ name: 'AdminSupportFeedbackDetail', params: { id: String(id) } })
}

function typeIcon(type: FeedbackType) {
  return { bug: '🐛', feature: '💡', performance: '⚡', other: '❓' }[type]
}

function statusBadge(status: FeedbackStatus) {
  const map: Record<FeedbackStatus, string> = {
    pending: 'badge-gray',
    processing: 'badge-warning',
    replied: 'badge-primary',
    closed: 'badge-gray'
  }
  return map[status]
}

function formatDate(iso: string) {
  return new Date(iso).toLocaleString()
}

onMounted(() => store.refresh())
// Refresh whenever any filter changes (debounced search applied on Enter).
watch(
  () => [store.filters.status, store.filters.type, store.filters.assignee, store.filters.unreadOnly, store.filters.q, store.filters.page],
  () => store.refresh()
)
</script>
