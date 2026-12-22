<template>
  <!-- 卡片四分区列表(V2 结构),与 PlazaModelPricingTable 共享定价计算逻辑。
       走 feature flag experimentalCardLayout 时启用;默认仍旧用表格渲染。
       仅覆盖最常见的 token 计费直给价路径;阶梯、按次、按图仍沿用表格实现。 -->
  <ul class="divide-y divide-gray-100 dark:divide-dark-700/60">
    <PlazaPricingRow
      v-for="{ model: m, period, key } in rows"
      :key="key"
      :title="m.name"
      :subtitle="m.name"
    >
      <template #badges>
        <span
          v-if="period"
          class="inline-flex items-center whitespace-nowrap rounded-md bg-gray-100 px-1.5 py-0.5 font-mono text-[10px] font-medium text-gray-500 dark:bg-dark-700/70 dark:text-dark-300"
        >
          <span v-if="m.time_pricing?.weekdays_only" class="mr-1 font-sans">{{ t('modelPlaza.table.timePricingWeekdays') }}</span>
          {{ formatTimeWindow(period) }}
        </span>
        <span
          v-if="platform && m.platform !== platform"
          :class="['inline-flex items-center rounded-md px-1.5 py-0.5 text-[10px] font-medium', platformBadgeLightClass(m.platform)]"
        >{{ platformLabel(m.platform) }}</span>
        <span
          v-if="billingMode(m) !== BILLING_MODE_TOKEN"
          class="rounded-md bg-gray-100 px-1.5 py-0.5 text-[10px] font-medium text-gray-500 dark:bg-dark-700/70 dark:text-dark-300"
        >{{ billingModeLabel(m) }}</span>
      </template>

      <template #paid>
        <div class="flex flex-wrap items-baseline gap-x-3 font-mono tabular-nums">
          <span v-for="col in triples(m, period, 'paid')" :key="col.label" class="whitespace-nowrap">
            <span class="mr-1 font-sans text-[10px] uppercase text-gray-400">{{ col.label }}</span>
            <span class="text-sm font-semibold text-gray-900 dark:text-white">{{ col.value }}</span>
          </span>
        </div>
      </template>

      <template #official>
        <div class="flex flex-wrap items-baseline gap-x-3 font-mono tabular-nums">
          <span v-for="col in triples(m, null, 'official')" :key="col.label" class="whitespace-nowrap">
            <span class="mr-1 font-sans text-[10px] uppercase text-gray-400 no-underline">{{ col.label }}</span>
            <span class="text-sm">{{ col.value }}</span>
          </span>
        </div>
      </template>

      <template #rate>
        <span
          v-if="period"
          class="font-mono text-base font-bold tabular-nums text-rose-600 dark:text-rose-400"
        >{{ formatRatePercent(periodRate(period)) }}</span>
        <template v-else-if="hasCustomRate">
          <span class="font-mono text-xs text-gray-400 line-through dark:text-dark-500">{{ formatRatePercent(rateMultiplier) }}</span>
          <span class="font-mono text-base font-bold tabular-nums text-primary-600 dark:text-primary-400">{{ formatRatePercent(effectiveRate) }}</span>
        </template>
        <span
          v-else
          class="font-mono text-base font-bold tabular-nums text-rose-600 dark:text-rose-400"
        >{{ formatRatePercent(effectiveRate) }}</span>
      </template>
    </PlazaPricingRow>
  </ul>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import PlazaPricingRow from './PlazaPricingRow.vue'
import { platformBadgeLightClass, platformLabel } from '@/utils/platformColors'
import { BILLING_MODE_TOKEN, BILLING_MODE_IMAGE, type BillingMode } from '@/constants/channel'
import type { PlazaModel, PlazaTimePricingPeriod } from '@/api/modelPlaza'

const props = defineProps<{
  models: PlazaModel[]
  platform?: string
  rateMultiplier: number
  userRateMultiplier?: number | null
}>()

const { t } = useI18n()
const PER_MILLION = 1_000_000
const PRICE_DECIMALS = 2
const RATE_DECIMALS = 2

const effectiveRate = computed(() => props.userRateMultiplier ?? props.rateMultiplier)
const hasCustomRate = computed(
  () => props.userRateMultiplier != null && props.userRateMultiplier !== props.rateMultiplier
)

function billingMode(m: PlazaModel): BillingMode {
  return (m.pricing?.billing_mode || BILLING_MODE_TOKEN) as BillingMode
}
function billingModeLabel(m: PlazaModel): string {
  return billingMode(m) === BILLING_MODE_IMAGE
    ? t('modelPlaza.table.perImage')
    : t('modelPlaza.table.perRequest')
}
function formatMoneyFixed(value: number | null | undefined, scale: number): string {
  if (value == null) return '-'
  const n = value * scale
  const s = n.toFixed(PRICE_DECIMALS)
  if (n > 0 && Number(s) === 0) return t('modelPlaza.table.tooSmall', { min: '$0.01' })
  return `$${s}`
}
function formatRatePercent(rate: number | null | undefined): string {
  if (rate == null || !Number.isFinite(rate)) return '-'
  return `${(rate * 100).toFixed(RATE_DECIMALS)}%`
}
function periodRate(period: PlazaTimePricingPeriod): number {
  return Math.round(effectiveRate.value * period.multiplier * 1000) / 1000
}
function priceWithRate(value: number | null | undefined, period: PlazaTimePricingPeriod | null): string {
  if (value == null) return '-'
  const rate = period ? periodRate(period) : effectiveRate.value
  return formatMoneyFixed(value * rate, PER_MILLION)
}
function priceRaw(value: number | null | undefined): string {
  if (value == null) return '-'
  return formatMoneyFixed(value, PER_MILLION)
}
function triples(m: PlazaModel, period: PlazaTimePricingPeriod | null, kind: 'paid' | 'official') {
  const source = kind === 'paid' ? m.pricing : m.official_pricing
  const render = kind === 'paid'
    ? (v: number | null | undefined) => priceWithRate(v, period)
    : priceRaw
  return [
    { label: t('modelPlaza.table.input'), value: render(source?.input_price) },
    { label: t('modelPlaza.table.output'), value: render(source?.output_price) },
    { label: t('modelPlaza.table.cache'), value: render(source?.cache_read_price ?? source?.cache_write_price) }
  ]
}
function formatTimeWindow(p: PlazaTimePricingPeriod): string {
  const clock = (v: string) => v.replace(/^(\d{2}:\d{2}):00$/, '$1')
  return `${clock(p.start_time)}–${clock(p.end_time)}`
}

interface PlazaRow {
  model: PlazaModel
  period: PlazaTimePricingPeriod | null
  key: string
}

const rows = computed<PlazaRow[]>(() =>
  props.models.flatMap((m) => {
    const base: PlazaRow = { model: m, period: null, key: `${m.platform}:${m.name}` }
    const periodRows = (m.time_pricing?.periods ?? []).map<PlazaRow>((p, idx) => ({
      model: m,
      period: p,
      key: `${m.platform}:${m.name}:${idx}`
    }))
    return [base, ...periodRows]
  })
)
</script>
