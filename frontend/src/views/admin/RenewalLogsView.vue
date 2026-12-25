<template>
  <AppLayout>
    <div class="space-y-5">
      <div class="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 class="text-xl font-semibold">{{ t('renewalLogs.title') }}</h1>
          <p class="mt-1 text-sm text-gray-500">{{ t('renewalLogs.description') }}</p>
        </div>
        <button class="btn btn-primary" :disabled="loading" data-testid="refresh" @click="refresh">
          {{ loading ? t('common.loading') : t('renewalLogs.refresh') }}
        </button>
      </div>
      <p v-if="error" role="alert" class="rounded-lg bg-red-50 p-3 text-red-700 dark:bg-red-950 dark:text-red-300">{{ error }}</p>
      <template v-if="summary">
        <div class="grid grid-cols-1 gap-3 sm:grid-cols-2 xl:grid-cols-4">
          <div class="card p-4"><p class="text-sm text-gray-500">{{ t('renewalLogs.total') }}</p><p class="mt-2 text-3xl font-semibold">{{ summary.summary.total_accounts }}</p><p class="mt-2 text-xs text-gray-500">{{ t('renewalLogs.oauth', { n: summary.summary.oauth_accounts }) }}</p></div>
          <div class="card p-4"><p class="text-sm text-gray-500">{{ t('renewalLogs.renewed') }}</p><p class="mt-2 text-3xl font-semibold text-emerald-600">{{ summary.summary.renewed_accounts_24h }}</p><p class="mt-2 text-xs text-gray-500">{{ t('renewalLogs.successTimes', { n: summary.summary.success_24h }) }}</p></div>
          <div class="card p-4"><p class="text-sm text-gray-500">{{ t('renewalLogs.currentErrors') }}</p><p class="mt-2 text-3xl font-semibold text-red-600">{{ summary.summary.error_accounts }}</p><p class="mt-2 text-xs text-gray-500">{{ t('renewalLogs.currentErrorsNote') }}</p></div>
          <div class="card p-4"><p class="text-sm text-gray-500">{{ t('renewalLogs.failed') }}</p><p class="mt-2 text-3xl font-semibold text-amber-600">{{ summary.summary.failed_accounts_24h }}</p><p class="mt-2 text-xs text-gray-500">{{ t('renewalLogs.failedTimes', { n: summary.summary.failed_24h }) }}</p></div>
        </div>
        <div class="card space-y-1 p-4 text-sm text-gray-500">
          <p>{{ t('renewalLogs.schedule', { minutes: summary.check_interval_minutes, hours: summary.refresh_before_expiry_hours }) }} · {{ summary.enabled ? t('common.enabled') : t('common.disabled') }}</p>
          <p>{{ t('renewalLogs.history', { days: summary.retention_days, since: formatTime(summary.summary.history_since) }) }}</p>
          <p>{{ t('renewalLogs.observed', { time: formatTime(summary.summary.observed_at), zone: timezone }) }}</p>
        </div>
      </template>
      <form class="card flex flex-wrap items-end gap-3 p-4" @submit.prevent="search">
        <label class="text-sm">{{ t('renewalLogs.start') }}<input v-model="filters.start" data-testid="start" type="datetime-local" class="input mt-1" /></label>
        <label class="text-sm">{{ t('renewalLogs.end') }}<input v-model="filters.end" type="datetime-local" class="input mt-1" /></label>
        <label class="text-sm">{{ t('renewalLogs.accountID') }}<input v-model="filters.account" data-testid="account" type="number" min="1" step="1" class="input mt-1 w-36" /></label>
        <label class="text-sm">{{ t('common.status') }}<select v-model="filters.status" data-testid="status" class="input mt-1"><option value="">{{ t('common.all') }}</option><option v-for="s in entryStates" :key="s" :value="s">{{ t(`renewalLogs.states.${s}`) }}</option></select></label>
        <button class="btn btn-primary" :disabled="loading" type="submit">{{ t('common.search') }}</button>
        <p class="w-full text-xs text-gray-500">{{ t('renewalLogs.filtersNote') }}</p>
      </form>
      <section class="card overflow-hidden">
        <div class="flex flex-wrap items-center justify-between gap-3 p-4"><h2 class="font-semibold">{{ t('renewalLogs.cycles') }}</h2><span class="text-sm text-gray-500">{{ t('renewalLogs.records', { n: cycles.total }) }}</span></div>
        <div class="overflow-x-auto">
          <table class="w-full whitespace-nowrap text-left text-sm">
            <thead class="bg-gray-50 text-gray-500 dark:bg-gray-800"><tr><th class="p-3">{{ t('renewalLogs.checkTime') }}</th><th class="p-3">{{ t('common.status') }}</th><th class="p-3">{{ t('renewalLogs.checked') }}</th><th class="p-3">{{ t('renewalLogs.states.success') }}</th><th class="p-3">{{ t('renewalLogs.states.failed') }}</th><th class="p-3">{{ t('renewalLogs.states.not_due') }}</th><th class="p-3">{{ t('renewalLogs.states.skipped') }}</th><th class="p-3">{{ t('common.actions') }}</th></tr></thead>
            <tbody><tr v-for="row in cycles.items" :key="row.id" class="border-t dark:border-gray-800" :class="selectedCycle === row.id ? 'bg-blue-50 dark:bg-blue-950' : ''"><td class="p-3"><div>{{ formatTime(row.started_at) }}</div><div class="text-xs text-gray-500">{{ t('renewalLogs.snapshot', { n: row.total_accounts }) }}</div></td><td class="p-3"><span :class="statusColor(row.status)">{{ stateLabel(row.status) }}</span><div v-if="row.reason" class="text-xs text-amber-600">{{ reasonLabel(row.reason) }}</div><div v-if="row.counts.running" class="text-xs text-gray-500">{{ t('renewalLogs.unfinished', { n: row.counts.running }) }}</div></td><td class="p-3">{{ row.counts.checked }}</td><td class="p-3 text-emerald-600">{{ row.counts.success }}</td><td class="p-3 text-red-600">{{ row.counts.failed }}</td><td class="p-3">{{ row.counts.not_due }}</td><td class="p-3">{{ row.counts.skipped }}</td><td class="p-3"><button class="btn btn-secondary" :disabled="loading" @click="selectCycle(row.id)">{{ t('renewalLogs.details') }}</button></td></tr>
            <tr v-if="!cycles.items.length"><td colspan="8" class="p-8 text-center text-gray-500">{{ t('common.noData') }}</td></tr></tbody>
          </table>
        </div>
        <div class="flex items-center justify-end gap-3 p-3"><button class="btn btn-secondary" :disabled="loading || cyclePage <= 1" @click="changeCyclePage(-1)">{{ t('renewalLogs.previous') }}</button><span>{{ cyclePage }}</span><button class="btn btn-secondary" :disabled="loading || cyclePage * 20 >= cycles.total" @click="changeCyclePage(1)">{{ t('renewalLogs.next') }}</button></div>
      </section>
      <section class="card overflow-hidden">
        <div class="flex flex-wrap items-center justify-between gap-3 p-4"><div><h2 class="font-semibold">{{ t('renewalLogs.accountDetails') }}</h2><p v-if="selectedCycle" class="mt-1 break-all text-xs text-gray-500">{{ t('renewalLogs.selectedCycle') }} {{ selectedCycle }}</p></div><button v-if="selectedCycle" class="btn btn-secondary" :disabled="loading" @click="selectCycle('')">{{ t('renewalLogs.allCycles') }}</button><span class="text-sm text-gray-500">{{ t('renewalLogs.records', { n: entries.total }) }}</span></div>
        <div class="overflow-x-auto">
          <table class="w-full text-left text-sm">
            <thead class="whitespace-nowrap bg-gray-50 text-gray-500 dark:bg-gray-800"><tr><th class="p-3">{{ t('renewalLogs.checkTime') }}</th><th class="p-3">{{ t('renewalLogs.account') }}</th><th class="p-3">{{ t('common.status') }}</th><th class="p-3">{{ t('renewalLogs.oldExpiry') }}</th><th class="p-3">{{ t('renewalLogs.newExpiry') }}</th><th class="p-3">{{ t('renewalLogs.reason') }}</th></tr></thead>
            <tbody><tr v-for="row in entries.items" :key="`${row.cycle_id}/${row.account_id}`" class="border-t align-top dark:border-gray-800"><td class="whitespace-nowrap p-3">{{ formatTime(row.started_at) }}<div class="text-xs text-gray-500">{{ duration(row) }}</div></td><td class="max-w-64 break-words p-3"><div>{{ row.account_name }}</div><div class="text-xs text-gray-500">#{{ row.account_id }} · {{ row.platform }}</div></td><td class="whitespace-nowrap p-3" :class="statusColor(row.status)">{{ stateLabel(row.status) }}</td><td class="whitespace-nowrap p-3">{{ formatTime(row.old_expires_at) }}</td><td class="whitespace-nowrap p-3">{{ formatTime(row.new_expires_at) }}</td><td class="min-w-48 p-3">{{ reasonLabel(row.reason) }}</td></tr>
            <tr v-if="!entries.items.length"><td colspan="6" class="p-8 text-center text-gray-500">{{ t('common.noData') }}</td></tr></tbody>
          </table>
        </div>
        <div class="flex items-center justify-end gap-3 p-3"><button class="btn btn-secondary" :disabled="loading || entryPage <= 1" @click="changeEntryPage(-1)">{{ t('renewalLogs.previous') }}</button><span>{{ entryPage }}</span><button class="btn btn-secondary" :disabled="loading || entryPage * 50 >= entries.total" @click="changeEntryPage(1)">{{ t('renewalLogs.next') }}</button></div>
      </section>
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import AppLayout from '@/components/layout/AppLayout.vue'
import { renewalLogs, type RenewalSummary, type RenewalCycle, type RenewalEntry, type RenewalPage, type RenewalQuery } from '@/api/admin/renewalLogs'
const { t, te } = useI18n()
const timezone = Intl.DateTimeFormat().resolvedOptions().timeZone
const filters = reactive({ start: '', end: '', account: '', status: '' })
const loading = ref(false), error = ref(''), selectedCycle = ref('')
const cyclePage = ref(1), entryPage = ref(1)
const summary = ref<RenewalSummary | null>(null)
const cycles = ref<RenewalPage<RenewalCycle>>({ items: [], total: 0, page: 1, page_size: 20 })
const entries = ref<RenewalPage<RenewalEntry>>({ items: [], total: 0, page: 1, page_size: 50 })
const entryStates = ['success', 'failed', 'skipped', 'not_due', 'running', 'interrupted']
const formatTime = (s: string | null) => s ? new Date(s).toLocaleString(undefined, { hour12: false }) : '—'
const stateLabel = (s: string) => te(`renewalLogs.states.${s}`) ? t(`renewalLogs.states.${s}`) : s
const reasonLabel = (s: string) => s ? (te(`renewalLogs.reasons.${s}`) ? t(`renewalLogs.reasons.${s}`) : s) : '—'
const statusColor = (s: string) => ['failed', 'incomplete', 'interrupted'].includes(s) ? 'text-red-600' : ['success', 'completed'].includes(s) ? 'text-emerald-600' : 'text-gray-500'
const duration = (e: RenewalEntry) => e.finished_at ? `${Math.max(0, (Date.parse(e.finished_at) - Date.parse(e.started_at)) / 1000).toFixed(1)} s` : '—'
function timeRange() {
  const start = filters.start ? new Date(filters.start).toISOString() : undefined
  const end = filters.end ? new Date(filters.end).toISOString() : new Date().toISOString()
  if (start && start > end) throw new Error('date range')
  return { start_time: start, end_time: end }
}
async function refresh() {
  if (loading.value) return
  loading.value = true; error.value = ''
  try {
    const range = timeRange()
    const account = filters.account ? Number(filters.account) : undefined
    if (account !== undefined && (!Number.isSafeInteger(account) || account < 1)) throw new Error('account ID')
    const query: RenewalQuery = { ...range, page: entryPage.value, page_size: 50, account_id: account, status: filters.status || undefined, cycle_id: selectedCycle.value || undefined }
    const [s, c, e] = await Promise.all([renewalLogs.summary(), renewalLogs.cycles({ ...range, page: cyclePage.value, page_size: 20 }), renewalLogs.entries(query)])
    summary.value = s; cycles.value = c; entries.value = e
  } catch { error.value = t('renewalLogs.loadError') }
  finally { loading.value = false }
}
function search() { cyclePage.value = 1; entryPage.value = 1; void refresh() }
function selectCycle(id: string) { selectedCycle.value = id; entryPage.value = 1; void refresh() }
function changeCyclePage(delta: number) { cyclePage.value += delta; void refresh() }
function changeEntryPage(delta: number) { entryPage.value += delta; void refresh() }
onMounted(refresh)
</script>
