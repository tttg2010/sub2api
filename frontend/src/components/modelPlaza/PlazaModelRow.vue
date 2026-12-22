<template>
  <li class="plaza-row border-t border-gray-200 dark:border-dark-700">
    <!-- 模型 -->
    <section class="area-model flex min-w-0 items-center gap-4 py-5 pl-5 pr-4">
      <span
        class="flex h-14 w-14 shrink-0 items-center justify-center rounded-2xl bg-stone-100 dark:bg-dark-700"
        :style="{ color: platformAccentColor(model.platform) }"
        aria-hidden="true"
      >
        <PlatformIcon :platform="model.platform as GroupPlatform" class="!h-7 !w-7" />
      </span>
      <div class="min-w-0">
        <h3 class="break-words text-lg font-bold leading-6 tracking-tight text-gray-950 dark:text-white">
          {{ modelDisplayName(model.name) }}
        </h3>
        <div class="mt-0.5 flex items-center gap-1">
          <code class="min-w-0 break-all font-mono text-[13px] text-gray-600 dark:text-dark-300">{{ model.name }}</code>
          <button
            type="button"
            class="inline-flex h-7 w-7 shrink-0 items-center justify-center rounded-md text-gray-500 transition-colors hover:bg-gray-100 hover:text-gray-900 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary-500 dark:text-dark-300 dark:hover:bg-dark-700 dark:hover:text-white"
            :title="t('modelPlaza.table.copyModelId', { model: model.name })"
            :aria-label="t('modelPlaza.table.copyModelId', { model: model.name })"
            @click="copyToClipboard(model.name)"
          >
            <Icon name="copy" size="sm" aria-hidden="true" />
          </button>
        </div>
        <div class="mt-1.5 flex flex-wrap items-center gap-1.5">
          <span class="tag" :title="group.description || undefined" data-tag="group">{{ group.name }}</span>
          <span v-if="period" class="tag" :title="periodHint" data-tag="period">
            <template v-if="model.time_pricing?.weekdays_only">{{ t('modelPlaza.table.timePricingWeekdays') }}&nbsp;</template>{{ formatTimeWindow(period) }}
          </span>
          <span v-if="group.is_exclusive" class="tag">{{ t('modelPlaza.badges.exclusive') }}</span>
          <span v-if="group.subscription_type === 'subscription'" class="tag">{{ t('modelPlaza.badges.subscription') }}</span>
          <span v-if="!tokenBilled" class="tag">{{ billingLabel }}</span>
          <span
            v-if="model.long_context_basis === 'marginal'"
            class="tag"
            :title="t('modelPlaza.table.tierHintMarginal')"
          >{{ t('modelPlaza.table.marginalBadge') }}</span>
          <span
            v-if="ignoresOfficialTiers(entry)"
            class="tag"
            :title="t('modelPlaza.detail.longContextDisabledNote')"
            data-tag="base-tier"
          >{{ t('modelPlaza.badges.baseTierOnly') }}</span>
          <span
            v-for="[effort, multiplier] in reasoningMultipliers(model)"
            :key="effort"
            class="tag tag-warn"
            :title="t('modelPlaza.table.reasoningMultiplierHint', { effort, multiplier })"
            :data-reasoning-effort="effort"
          >{{ t('modelPlaza.table.reasoningMultiplierBadge', { effort, multiplier }) }}</span>
          <span v-if="peakWindow" class="tag tag-warn" data-tag="peak">{{
            t('modelPlaza.detail.peakNote', { window: peakWindow })
          }}</span>
        </div>
      </div>
    </section>

    <!-- 实付价 -->
    <section class="area-paid price-section text-gray-950 dark:text-white" data-section="paid">
      <h4 class="section-title text-gray-600 dark:text-dark-300">
        {{ t('modelPlaza.table.paidPrice') }}<template v-if="tokenBilled"> · {{ t('modelPlaza.table.unitPerMillion') }}</template>
      </h4>
      <PlazaPriceTiers v-if="tokenBilled" :tiers="paidTiers(entry)" :tier-hint="tierHint" />
      <dl v-else-if="requests.length" class="flex flex-wrap gap-x-6 gap-y-2 tabular-nums">
        <div v-for="(item, idx) in requests" :key="idx">
          <dt v-if="item.label" class="text-xs leading-5">{{ item.label }}</dt>
          <dd class="whitespace-nowrap text-xl font-semibold leading-7">
            {{ item.price }}<span class="ml-1 text-xs font-normal text-gray-500 dark:text-dark-400">{{ unitSuffix }}</span>
          </dd>
        </div>
      </dl>
      <p v-else class="text-sm text-gray-500 dark:text-dark-400">{{ t('modelPlaza.detail.noPricing') }}</p>
    </section>

    <!-- 官方价:仅在同量纲且确有折扣时划线 -->
    <section class="area-official price-section text-gray-500 dark:text-dark-400" data-section="official">
      <h4 class="section-title">{{ t('modelPlaza.table.officialPrice') }}</h4>
      <PlazaPriceTiers v-if="official.length" :tiers="official" :struck="tokenBilled && rate < 1" :tier-hint="t('modelPlaza.table.tierHint')" />
      <p v-else class="text-xl leading-7">-</p>
    </section>

    <!-- 折扣倍率 -->
    <section
      class="area-rate flex flex-col justify-center bg-rose-50 px-5 py-5 dark:bg-rose-500/10"
      data-section="rate"
      :title="rateHint"
    >
      <h4 class="text-sm text-gray-700 dark:text-dark-200">{{ t('modelPlaza.table.rate') }}</h4>
      <span v-if="originalRate != null" class="text-sm tabular-nums text-gray-500 line-through dark:text-dark-400" data-rate="original">{{ formatRate(originalRate) }}</span>
      <strong class="whitespace-nowrap text-3xl font-bold tabular-nums tracking-tight text-rose-600 dark:text-rose-400" data-rate="effective">{{ formatRate(rate) }}</strong>
    </section>
  </li>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import PlatformIcon from '@/components/common/PlatformIcon.vue'
import PlazaPriceTiers from './PlazaPriceTiers.vue'
import { useClipboard } from '@/composables/useClipboard'
import { BILLING_MODE_IMAGE } from '@/constants/channel'
import { platformAccentColor } from '@/utils/platformColors'
import type { GroupPlatform } from '@/types'
import {
  billingMode,
  entryRate,
  formatRate,
  formatTimeWindow,
  groupRate,
  ignoresOfficialTiers,
  isTokenBilled,
  modelDisplayName,
  officialTiers,
  paidTiers,
  reasoningMultipliers,
  replacedRate,
  requestPrices,
  type PlazaEntry
} from './plazaPricing'

const props = defineProps<{
  entry: PlazaEntry
  /** 分组高峰窗口描述,空串 = 未启用。行内价格均不含高峰倍率。 */
  peakWindow: string
}>()

const { t } = useI18n()
const { copyToClipboard } = useClipboard()

const group = computed(() => props.entry.group)
const model = computed(() => props.entry.model)
const period = computed(() => props.entry.period)

const tokenBilled = computed(() => isTokenBilled(model.value))
const isImage = computed(() => billingMode(model.value) === BILLING_MODE_IMAGE)
const billingLabel = computed(() => t(isImage.value ? 'modelPlaza.table.perImage' : 'modelPlaza.table.perRequest'))
const unitSuffix = computed(() => t(isImage.value ? 'modelPlaza.table.perUnitImage' : 'modelPlaza.table.perUnitRequest'))

const rate = computed(() => entryRate(props.entry))
const originalRate = computed(() => replacedRate(props.entry))
const requests = computed(() => requestPrices(props.entry))
const official = computed(() => officialTiers(model.value))

const tierHint = computed(() =>
  t(model.value.long_context_basis === 'marginal' ? 'modelPlaza.table.tierHintMarginal' : 'modelPlaza.table.tierHint')
)

const rateHint = computed(() =>
  period.value
    ? t('modelPlaza.table.timePricingRateHint', { rate: formatRate(groupRate(group.value)), multiplier: period.value.multiplier })
    : undefined
)

/** 时段说明;分组启用高峰时追加披露,重叠部分实付还会再乘高峰倍率。 */
const periodHint = computed(() => {
  const timing = model.value.time_pricing
  const hint = t(
    timing?.weekdays_only ? 'modelPlaza.table.timePricingRowHintWeekdays' : 'modelPlaza.table.timePricingRowHint',
    { timezone: timing?.timezone }
  )
  if (!props.peakWindow) return hint
  return hint + t('modelPlaza.table.timePricingRowHintPeak', {
    window: props.peakWindow,
    multiplier: group.value.peak_rate_multiplier
  })
})
</script>

<style scoped>
/* 断点取自列表容器宽度(见 ModelPlazaContent 的 container),后台内嵌有侧栏时同样适用 */
.plaza-row {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  grid-template-areas:
    'model rate'
    'paid paid'
    'official official';
}

.area-model { grid-area: model; }
.area-paid { grid-area: paid; }
.area-official { grid-area: official; }
.area-rate { grid-area: rate; }

.price-section {
  @apply min-w-0 border-t border-gray-100 px-5 py-4 dark:border-dark-700;
}

.section-title {
  @apply mb-1.5 text-[11px] font-medium uppercase leading-4 tracking-wide;
}

.tag {
  @apply inline-flex items-center rounded-md bg-gray-100 px-1.5 py-0.5 text-[11px] font-medium text-gray-600 dark:bg-dark-700 dark:text-dark-200;
}

.tag-warn {
  @apply bg-amber-50 text-amber-800 dark:bg-amber-900/20 dark:text-amber-300;
}

@container plaza (max-width: 479.98px) {
  .area-model { @apply gap-3 pl-4 pr-3; }
  .area-model > :first-child { @apply h-10 w-10 rounded-xl; }
  .area-rate { @apply px-3; }
  .area-rate strong { @apply text-xl; }
  .price-section { @apply px-4; }
}

@container plaza (min-width: 640px) {
  .plaza-row {
    grid-template-columns: repeat(2, minmax(0, 1fr)) 150px;
    grid-template-areas:
      'model model rate'
      'paid official rate';
  }
}

@container plaza (min-width: 1000px) {
  .plaza-row {
    grid-template-columns: minmax(0, 27fr) minmax(0, 28fr) minmax(0, 29fr) minmax(168px, 16fr);
    grid-template-areas: 'model paid official rate';
  }

  /* 分隔线上下留白,不与行线相接 */
  .price-section {
    @apply my-5 flex flex-col justify-center border-l border-t-0 border-gray-200 px-6 py-0 dark:border-dark-700;
  }
}
</style>
