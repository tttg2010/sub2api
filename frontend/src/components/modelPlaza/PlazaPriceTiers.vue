<template>
  <!-- 输入 / 输出 / 缓存三列;多档时每档一行,档位标签单独占一列以保证各列对齐 -->
  <div class="tiers" :class="{ 'tiers-multi': multi }">
    <span v-if="multi" aria-hidden="true"></span>
    <span class="tier-label">{{ t('modelPlaza.table.input') }}</span>
    <span v-if="!multi" aria-hidden="true"></span>
    <span class="tier-label">{{ t('modelPlaza.table.output') }}</span>
    <span v-if="!multi" aria-hidden="true"></span>
    <span class="tier-label">{{ t('modelPlaza.table.cache') }}</span>

    <template v-for="(tier, idx) in tiers" :key="idx">
      <span v-if="multi" class="self-center whitespace-nowrap text-xs text-gray-500 dark:text-dark-400" :title="tierHint">{{ tier.label }}</span>
      <span class="tier-price" :class="{ 'line-through': struck }" data-price="input">{{ tier.input }}</span>
      <span v-if="!multi" class="tier-dot" aria-hidden="true"></span>
      <span class="tier-price" :class="{ 'line-through': struck }" data-price="output">{{ tier.output }}</span>
      <span v-if="!multi" class="tier-dot" aria-hidden="true"></span>
      <span class="tier-price" :class="{ 'line-through': struck }" :title="t('modelPlaza.table.cacheRead')" data-price="cache">{{ tier.cacheRead }}</span>
      <!-- 缓存写入单价与读取相差一个量级以上,必须单独标明 -->
      <span
        v-if="writePrices(tier)"
        class="tier-write"
        data-price="cache-write"
      >{{ t('modelPlaza.table.cacheWrite') }} {{ writePrices(tier) }}</span>
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { PlazaPriceTier } from './plazaPricing'

const props = defineProps<{
  tiers: PlazaPriceTier[]
  /** 划线展示(官方原价)。 */
  struck?: boolean
  tierHint?: string
}>()

const { t } = useI18n()
const multi = computed(() => props.tiers.length > 1 || !!props.tiers[0]?.label)

/** “$3.75 · 1h $6.00”;均未配置时为空串。 */
function writePrices(tier: PlazaPriceTier): string {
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
  grid-template-columns: repeat(5, auto);
  justify-content: space-between;
  column-gap: 0.5rem;
  font-variant-numeric: tabular-nums;
}

.tiers-multi {
  grid-template-columns: repeat(4, auto);
  column-gap: 0.875rem;
}

.tier-label {
  @apply text-xs leading-5;
}

.tier-price {
  @apply whitespace-nowrap text-xl font-semibold leading-7;
}

.tiers-multi .tier-price {
  @apply text-sm leading-6;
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
  @apply text-right text-xs leading-5 text-gray-500 dark:text-dark-400;
}
</style>
