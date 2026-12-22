<template>
  <div class="space-y-5">
    <!-- 全局价格说明(管理员配置,Markdown) -->
    <div
      v-if="descriptionHtml"
      class="plaza-description rounded-2xl border border-gray-100 bg-white px-5 py-4 text-sm shadow-card dark:border-dark-700/50 dark:bg-dark-800/50"
      v-html="descriptionHtml"
    ></div>

    <!-- 未登录提示 -->
    <p v-if="!isAuthenticated" class="flex items-center gap-1.5 text-xs text-gray-500 dark:text-dark-400">
      <Icon name="infoCircle" size="xs" class="h-3.5 w-3.5" />
      {{ t('modelPlaza.anonymousHint') }}
    </p>

    <!-- 加载/错误 -->
    <div v-if="loading" class="flex min-h-[240px] items-center justify-center" role="status" :aria-label="t('modelPlaza.loading')">
      <div class="h-8 w-8 animate-spin rounded-full border-2 border-primary-600/25 border-t-primary-600 dark:border-primary-400/25 dark:border-t-primary-400"></div>
    </div>
    <div
      v-else-if="error"
      role="alert"
      class="rounded-2xl border border-red-200 bg-red-50 px-5 py-8 text-center text-sm text-red-600 dark:border-red-500/30 dark:bg-red-500/10 dark:text-red-300"
    >
      {{ t('modelPlaza.loadFailed') }}
    </div>

    <div v-else class="overflow-hidden rounded-2xl border border-gray-200 bg-white shadow-card dark:border-dark-700 dark:bg-dark-900">
      <!-- 页头:平台 | 系列名 + 排序 -->
      <header class="flex flex-wrap items-center justify-between gap-4 bg-gray-50 px-5 py-5 dark:bg-dark-800">
        <div class="flex min-w-0 items-center gap-4">
          <template v-if="headerPlatform">
            <span class="inline-flex items-center gap-2 rounded-xl bg-gray-200/60 px-3 py-1.5 text-base font-semibold text-gray-900 dark:bg-dark-700 dark:text-white">
              <PlatformIcon :platform="headerPlatform as GroupPlatform" size="md" :style="{ color: platformAccentColor(headerPlatform) }" />
              {{ platformLabel(headerPlatform) }}
            </span>
            <span class="h-8 w-px bg-gray-300 dark:bg-dark-600" aria-hidden="true"></span>
          </template>
          <component :is="embedded ? 'h2' : 'h1'" class="truncate text-2xl font-bold tracking-tight text-gray-950 dark:text-white sm:text-3xl">
            {{ headerPlatform ? t('modelPlaza.seriesTitle', { name: platformSeriesName(headerPlatform) }) : t('modelPlaza.allModels') }}
          </component>
        </div>
        <div class="flex w-full flex-wrap gap-3 sm:w-auto">
          <div v-if="groupOptions.length > 2" class="min-w-0 flex-1 sm:w-44 sm:flex-none">
            <Select v-model="selectedGroupId" :options="groupOptions" :aria-label="t('modelPlaza.filters.groupLabel')" />
          </div>
          <div class="min-w-0 flex-1 sm:w-44 sm:flex-none">
            <Select v-model="sort" :options="sortOptions" :searchable="false" :aria-label="t('modelPlaza.sort.label')" />
          </div>
        </div>
      </header>

      <!-- 平台筛选 + 搜索 -->
      <div class="flex flex-wrap items-center justify-between gap-4 border-t border-gray-200 px-5 py-5 dark:border-dark-700">
        <div class="flex flex-wrap gap-3" role="group" :aria-label="t('modelPlaza.filters.platformLabel')">
          <button
            v-for="p in ['all', ...platforms]"
            :key="p"
            type="button"
            class="rounded-xl border px-4 py-2 text-sm font-medium transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary-500 focus-visible:ring-offset-2 dark:focus-visible:ring-offset-dark-900"
            :class="p === selectedPlatform
              ? 'border-gray-900 bg-gray-900 text-white dark:border-white dark:bg-white dark:text-gray-900'
              : 'border-gray-200 bg-white text-gray-800 hover:border-gray-300 hover:bg-gray-50 dark:border-dark-600 dark:bg-dark-800 dark:text-dark-100 dark:hover:bg-dark-700'"
            :aria-pressed="p === selectedPlatform"
            @click="selectPlatform(p)"
          >
            {{ p === 'all' ? t('modelPlaza.filters.allPlatforms') : platformLabel(p) }}
          </button>
        </div>
        <div class="relative w-full lg:w-96">
          <Icon name="search" size="md" class="pointer-events-none absolute left-3.5 top-1/2 -translate-y-1/2 text-gray-500 dark:text-dark-400" />
          <input
            v-model="searchQuery"
            type="text"
            :placeholder="t('modelPlaza.filters.searchPlaceholder')"
            :aria-label="t('modelPlaza.filters.searchPlaceholder')"
            class="input pl-11 pr-10"
          />
          <button
            v-if="searchQuery"
            type="button"
            class="absolute right-1.5 top-1/2 flex h-8 w-8 -translate-y-1/2 items-center justify-center rounded-lg text-gray-500 transition-colors hover:text-gray-900 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary-500 dark:text-dark-400 dark:hover:text-white"
            :aria-label="t('modelPlaza.filters.clearSearch')"
            @click="searchQuery = ''"
          >
            <Icon name="x" size="sm" />
          </button>
        </div>
      </div>

      <!-- 选中单个分组时展示其说明 -->
      <p
        v-if="selectedGroup?.description"
        class="border-t border-gray-200 px-5 py-3 text-sm text-gray-600 dark:border-dark-700 dark:text-dark-300"
      >
        {{ selectedGroup.description }}
      </p>

      <div class="plaza-list">
        <ul v-if="rows.length > 0">
          <PlazaModelRow v-for="row in rows" :key="row.key" :entry="row" :peak-window="peakWindow(row.group)" />
        </ul>
        <p v-else class="border-t border-gray-200 px-5 py-16 text-center text-sm text-gray-500 dark:border-dark-700 dark:text-dark-400">
          {{ searchQuery.trim() ? t('modelPlaza.noSearchResult') : t('modelPlaza.empty') }}
        </p>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { marked } from 'marked'
import DOMPurify from 'dompurify'
import Icon from '@/components/icons/Icon.vue'
import PlatformIcon from '@/components/common/PlatformIcon.vue'
import Select from '@/components/common/Select.vue'
import PlazaModelRow from './PlazaModelRow.vue'
import type { ModelPlazaGroup, ModelPlazaResponse } from '@/api/modelPlaza'
import type { GroupPlatform } from '@/types'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'
import { platformAccentColor, platformLabel } from '@/utils/platformColors'
import { formatPeakRateWindow, hasPeakRate, serverTimezoneLabel } from '@/utils/peak-rate'
import {
  modelDisplayName,
  platformSeriesName,
  sortEntries,
  sortPlatforms,
  toEntries,
  withPeriodRows,
  type PlazaSort
} from './plazaPricing'

const props = defineProps<{
  response: ModelPlazaResponse | null
  loading: boolean
  error?: boolean
  /** 后台内嵌形态(AppLayout 内):页面标题由 AppHeader 提供。 */
  embedded?: boolean
}>()

const { t } = useI18n()
const appStore = useAppStore()
const authStore = useAuthStore()
const isAuthenticated = computed(() => authStore.isAuthenticated)

const selectedPlatform = ref('all')
const selectedGroupId = ref<number | 'all'>('all')
const sort = ref<PlazaSort>('rate-asc')
const searchQuery = ref('')

const descriptionHtml = computed(() => {
  const md = props.response?.description?.trim()
  return md ? DOMPurify.sanitize(marked.parse(md) as string) : ''
})

const entries = computed(() => toEntries(props.response?.groups ?? []))

/** 平台取自模型而非分组,Composite 分组内的模型归到各自平台下。 */
const platforms = computed(() => sortPlatforms([...new Set(entries.value.map((e) => e.model.platform).filter(Boolean))]))

const platformEntries = computed(() =>
  selectedPlatform.value === 'all'
    ? entries.value
    : entries.value.filter((e) => e.model.platform === selectedPlatform.value)
)

const availableGroups = computed(() => [...new Set(platformEntries.value.map((e) => e.group))])

const groupOptions = computed(() => [
  { value: 'all', label: t('modelPlaza.filters.allGroups') },
  ...availableGroups.value.map((g) => ({ value: g.id, label: g.name }))
])

const selectedGroup = computed(() => availableGroups.value.find((g) => g.id === selectedGroupId.value))

const sortOptions = computed(() => [
  { value: 'rate-asc', label: t('modelPlaza.sort.rateAsc') },
  { value: 'rate-desc', label: t('modelPlaza.sort.rateDesc') },
  { value: 'price-asc', label: t('modelPlaza.sort.priceAsc') },
  { value: 'price-desc', label: t('modelPlaza.sort.priceDesc') }
])

/** 页头展示的平台:已选平台,或数据中唯一的平台;否则为空(全部模型)。 */
const headerPlatform = computed(() => {
  if (selectedPlatform.value !== 'all') return selectedPlatform.value
  return platforms.value.length === 1 ? platforms.value[0] : ''
})

/** 切换平台后,原分组若不含该平台的模型则重置,避免落入无结果的组合。 */
function selectPlatform(platform: string) {
  selectedPlatform.value = platform
  if (!selectedGroup.value) selectedGroupId.value = 'all'
}

const rows = computed(() => {
  const query = searchQuery.value.trim().toLowerCase()
  const matched = platformEntries.value.filter(
    ({ group, model }) =>
      (selectedGroupId.value === 'all' || group.id === selectedGroupId.value) &&
      (!query ||
        model.name.toLowerCase().includes(query) ||
        modelDisplayName(model.name).toLowerCase().includes(query))
  )
  return withPeriodRows(sortEntries(matched, sort.value))
})

function peakWindow(group: ModelPlazaGroup): string {
  return hasPeakRate(group)
    ? formatPeakRateWindow(group, serverTimezoneLabel(appStore.cachedPublicSettings?.server_utc_offset))
    : ''
}
</script>

<style scoped>
.plaza-list {
  container: plaza / inline-size;
}

.plaza-description {
  line-height: 1.7;
  overflow-wrap: anywhere;
}

.plaza-description :deep(h1),
.plaza-description :deep(h2),
.plaza-description :deep(h3) {
  @apply mb-2 mt-3 font-semibold text-gray-900 first:mt-0 dark:text-white;
}

.plaza-description :deep(p) {
  @apply mb-2 text-gray-700 last:mb-0 dark:text-dark-200;
}

.plaza-description :deep(a) {
  @apply text-primary-600 underline underline-offset-4 hover:text-primary-700 dark:text-primary-300;
}

.plaza-description :deep(ul) {
  @apply mb-2 list-disc pl-5;
}

.plaza-description :deep(ol) {
  @apply mb-2 list-decimal pl-5;
}

.plaza-description :deep(li) {
  @apply mb-0.5 text-gray-700 dark:text-dark-200;
}

.plaza-description :deep(code) {
  @apply rounded bg-gray-100 px-1.5 py-0.5 font-mono text-xs dark:bg-dark-800;
}

.plaza-description :deep(blockquote) {
  @apply my-2 border-l-4 border-gray-300 pl-3 text-gray-600 dark:border-dark-600 dark:text-dark-300;
}
</style>
