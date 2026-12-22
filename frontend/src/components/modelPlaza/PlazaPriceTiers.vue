<template>
  <!-- 现价在上,官方价以小字列在同一列的正下方,便于逐项对比 -->
  <div class="tiers" :class="{ 'tiers-multi': multi }">
    <span class="tier-label col-input">{{ t('modelPlaza.table.input') }}</span>
    <span class="tier-label col-output">{{ t('modelPlaza.table.output') }}</span>
    <span class="tier-label col-cache">{{ t('modelPlaza.table.cache') }}</span>

    <template v-for="(row, idx) in rows" :key="idx">
      <template v-if="row.paid">
        <span class="tier-lead" :title="row.paid.label ? tierHint : undefined">{{ row.paid.label || t('modelPlaza.table.currentPrice') }}</span>
        <span class="tier-price col-input" data-price="input">{{ row.paid.input }}</span>
        <span v-if="!multi" class="tier-dot col-dot-1" aria-hidden="true"></span>
        <span class="tier-price col-output" data-price="output">{{ row.paid.output }}</span>
        <span v-if="!multi" class="tier-dot col-dot-2" aria-hidden="true"></span>
        <span class="tier-price col-cache" :title="t('modelPlaza.table.cacheRead')" data-price="cache">{{ row.paid.cacheRead }}</span>
      </template>

      <template v-if="row.official">
        <span class="tier-lead">{{ t('modelPlaza.table.officialPrice') }}<template v-if="!row.paid && row.official.label">&nbsp;{{ row.official.label }}</template></span>
        <span class="tier-official col-input" :class="{ 'line-through': struck }" data-official="input">{{ row.official.input }}</span>
        <span class="tier-official col-output" :class="{ 'line-through': struck }" data-official="output">{{ row.official.output }}</span>
        <span class="tier-official col-cache" :class="{ 'line-through': struck }" :title="t('modelPlaza.table.cacheRead')" data-official="cache">{{ row.official.cacheRead }}</span>
      </template>

      <!-- 缓存写入单价与读取相差一个量级以上,必须单独标明 -->
      <span v-if="writePrices(row.paid) || writePrices(row.official)" class="tier-write" data-price="cache-write">
        {{ t('modelPlaza.table.cacheWrite') }}
        <span v-if="writePrices(row.paid)" class="font-medium text-gray-800 dark:text-dark-100">{{ writePrices(row.paid) }}</span>
        <span v-if="writePrices(row.official)" class="ml-1.5" data-official="cache-write">{{ t('modelPlaza.table.officialPrice') }} <span :class="{ 'line-through': struck }">{{ writePrices(row.official) }}</span></span>
      </span>
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { PlazaPriceTier } from './plazaPricing'

const props = defineProps<{
  paid: PlazaPriceTier[]
  official: PlazaPriceTier[]
  /** 官方价划线(确有折扣时)。 */
  struck?: boolean
  tierHint?: string
}>()

const { t } = useI18n()
const multi = computed(() => props.paid.length > 1 || !!props.paid[0]?.label)

interface PriceRow {
  paid?: PlazaPriceTier
  official?: PlazaPriceTier
}

/** 档位一致时逐档配对;不一致(如分组只按基础档计费)时官方各档带标签列在现价之后,避免错配。 */
const rows = computed<PriceRow[]>(() => {
  const { paid, official } = props
  const paired = paid.length === official.length && paid.every((tier, i) => tier.label === official[i].label)
  return paired
    ? paid.map((tier, i) => ({ paid: tier, official: official[i] }))
    : [...paid.map((tier) => ({ paid: tier })), ...official.map((tier) => ({ official: tier }))]
})

/** “$3.75 · 1h $6.00”;均未配置时为空串。 */
function writePrices(tier?: PlazaPriceTier): string {
  if (!tier) return ''
  return [
    tier.cacheWrite,
    tier.cacheWrite1h && `1h ${tier.cacheWrite1h}`,
    tier.cacheWrite12h && `12h ${tier.cacheWrite12h}`
  ]
    .filter(Boolean)
    .join(' · ')
}
</script>

<style scoped>
.tiers {
  display: grid;
  grid-template-columns: repeat(6, auto);
  justify-content: space-between;
  align-items: baseline;
  column-gap: 0.5rem;
  font-variant-numeric: tabular-nums;
}

.tier-lead { grid-column: 1; }
.col-input { grid-column: 2; }
.col-dot-1 { grid-column: 3; }
.col-output { grid-column: 4; }
.col-dot-2 { grid-column: 5; }
.col-cache { grid-column: 6; }

.tier-label {
  @apply text-xs leading-5 text-gray-600 dark:text-dark-300;
}

.tier-lead {
  @apply whitespace-nowrap text-xs text-gray-500 dark:text-dark-400;
}

.tier-price {
  @apply whitespace-nowrap text-xl font-semibold leading-7;
}

.tiers-multi .tier-price {
  @apply text-base leading-6;
}

.tier-official {
  @apply whitespace-nowrap text-xs leading-5 text-gray-500 dark:text-dark-400;
}

.tier-dot {
  align-self: center;
  width: 3px;
  height: 3px;
  border-radius: 9999px;
  background: currentColor;
  opacity: 0.7;
}

.tier-write {
  grid-column: 1 / -1;
  @apply mt-1 text-xs leading-5 text-gray-500 dark:text-dark-400;
}

.tiers-multi .tier-write {
  @apply mb-2 mt-0;
}

.tier-write:last-child {
  margin-bottom: 0;
}
</style>
