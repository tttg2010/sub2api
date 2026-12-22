<template>
  <!-- 卡片四分区行:品牌/实付/官方/倍率,替代旧表格行 -->
  <li class="pz-card grid grid-cols-[1.6fr_1.6fr_1.6fr_0.9fr] items-stretch divide-x divide-gray-100 border-b border-gray-100 last:border-b-0 hover:bg-gray-50/70 dark:divide-dark-700/60 dark:border-dark-800 dark:hover:bg-dark-800/50">
    <!-- 1. 品牌 + 模型名 + 复制 ID -->
    <section class="flex items-start gap-3 px-5 py-3">
      <div class="flex min-w-0 flex-col gap-0.5">
        <div class="flex items-center gap-1">
          <span class="truncate font-semibold text-gray-900 dark:text-white">{{ title }}</span>
          <button
            type="button"
            class="inline-flex h-6 w-6 shrink-0 items-center justify-center rounded text-gray-400 transition-colors hover:bg-gray-100 hover:text-primary-600 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary-500 dark:text-dark-300 dark:hover:bg-dark-700 dark:hover:text-primary-400"
            :title="t('modelPlaza.table.copyModelId', { model: title })"
            :aria-label="t('modelPlaza.table.copyModelId', { model: title })"
            @click="copyToClipboard(title)"
          >
            <Icon name="copy" size="sm" aria-hidden="true" />
          </button>
        </div>
        <code
          v-if="subtitle"
          class="font-mono text-[11px] leading-tight text-gray-500 dark:text-dark-400"
        >{{ subtitle }}</code>
        <div v-if="$slots.badges" class="mt-1 flex flex-wrap items-center gap-1.5">
          <slot name="badges" />
        </div>
      </div>
    </section>

    <!-- 2. 实付价 -->
    <section class="flex flex-col gap-1 px-4 py-3">
      <span class="text-[10px] font-medium uppercase tracking-wider text-gray-400 dark:text-dark-500">
        {{ t('modelPlaza.table.paidPrice') }}
        <span class="ml-1 normal-case font-normal text-gray-400 dark:text-dark-500">{{ t('modelPlaza.table.unitPerMillion') }}</span>
      </span>
      <slot name="paid" />
    </section>

    <!-- 3. 官方价(划掉) -->
    <section class="flex flex-col gap-1 px-4 py-3">
      <span class="text-[10px] font-medium uppercase tracking-wider text-gray-300 dark:text-dark-600">
        {{ t('modelPlaza.table.officialPrice') }}
      </span>
      <div class="text-gray-400 line-through dark:text-dark-500">
        <slot name="official" />
      </div>
    </section>

    <!-- 4. 折扣倍率(红块) -->
    <aside class="pz-card-rate flex flex-col items-end justify-center gap-0.5 px-5 py-3">
      <span class="text-[10px] font-medium uppercase tracking-wider text-gray-400 dark:text-dark-500">
        {{ t('modelPlaza.table.rate') }}
      </span>
      <slot name="rate" />
    </aside>
  </li>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import { useClipboard } from '@/composables/useClipboard'

defineProps<{
  /** 模型展示名 */
  title: string
  /** 模型 id (code 字体展示) */
  subtitle?: string | null
}>()

const { t } = useI18n()
const { copyToClipboard } = useClipboard()
</script>

<style scoped>
.pz-card-rate {
  background-color: rgb(254 242 242 / 0.6);
}

.dark .pz-card-rate {
  background-color: rgb(244 63 94 / 0.08);
}
</style>
