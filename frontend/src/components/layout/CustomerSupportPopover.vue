<template>
  <div class="relative" ref="wrapRef">
    <!-- Trigger: headset icon, matches .btn-ghost .btn-icon layout used by sibling bell/grid -->
    <button
      type="button"
      class="relative flex h-9 w-9 items-center justify-center rounded-lg text-gray-600 transition-colors hover:bg-gray-100 hover:text-gray-900 dark:text-dark-400 dark:hover:bg-dark-800 dark:hover:text-white"
      :class="{ 'bg-emerald-50 text-emerald-600 dark:bg-emerald-900/20 dark:text-emerald-400': open }"
      :title="t('nav.customerSupport')"
      :aria-label="t('nav.customerSupport')"
      aria-haspopup="dialog"
      :aria-expanded="open"
      @click.stop="toggle"
    >
      <!-- Inline headset SVG keeps the trigger icon self-contained (Icon.vue has no headset glyph) -->
      <svg
        class="h-5 w-5"
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        stroke-width="1.6"
        stroke-linecap="round"
        stroke-linejoin="round"
      >
        <path d="M3 18v-6a9 9 0 1118 0v6" />
        <path d="M21 19a2 2 0 01-2 2h-1v-6h3v4zM3 19a2 2 0 002 2h1v-6H3v4z" />
      </svg>
    </button>

    <!-- Popover -->
    <transition
      enter-active-class="transition duration-150 ease-out"
      enter-from-class="opacity-0 scale-95 -translate-y-1"
      enter-to-class="opacity-100 scale-100 translate-y-0"
      leave-active-class="transition duration-100 ease-in"
      leave-from-class="opacity-100 scale-100 translate-y-0"
      leave-to-class="opacity-0 scale-95 -translate-y-1"
    >
      <div
        v-if="open"
        class="absolute right-0 top-full z-40 mt-2 w-[420px] origin-top-right rounded-2xl border border-gray-200 bg-white p-4 shadow-xl dark:border-dark-700 dark:bg-dark-800"
        role="dialog"
        :aria-label="t('nav.customerSupport')"
      >
        <!-- Pointer arrow -->
        <span
          aria-hidden="true"
          class="absolute -top-1.5 right-5 h-3 w-3 rotate-45 border-l border-t border-gray-200 bg-white dark:border-dark-700 dark:bg-dark-800"
        />

        <!-- Header -->
        <div class="mb-3 flex items-start justify-between">
          <div>
            <h3 class="flex items-center gap-1.5 text-sm font-semibold text-gray-900 dark:text-white">
              <span class="inline-block h-3.5 w-3.5 rounded-sm bg-[#07c160]" aria-hidden="true" />
              {{ t('customerSupport.title') }}
            </h3>
            <p class="mt-0.5 text-xs text-gray-500 dark:text-dark-400">
              {{ t('customerSupport.subtitle') }}
            </p>
          </div>
          <button
            type="button"
            class="flex h-6 w-6 items-center justify-center rounded-md text-gray-400 hover:bg-gray-100 hover:text-gray-700 dark:hover:bg-dark-700 dark:hover:text-dark-200"
            :aria-label="t('common.close')"
            @click.stop="close"
          >
            <svg class="h-4 w-4" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
              <path d="M18 6L6 18M6 6l12 12" />
            </svg>
          </button>
        </div>

        <!-- 2x2 grid of QR cards -->
        <div class="grid grid-cols-2 gap-2.5">
          <div
            v-for="role in roles"
            :key="role.key"
            class="group cursor-default rounded-xl border border-gray-200 bg-gray-50 p-3 transition-all hover:-translate-y-0.5 hover:border-emerald-500 hover:bg-white dark:border-dark-700 dark:bg-dark-900/40 dark:hover:bg-dark-800"
          >
            <!-- QR -->
            <div class="rounded-lg border border-gray-100 bg-white p-2 dark:border-dark-700">
              <img
                v-if="role.src"
                :src="role.src"
                :alt="t(role.i18nName)"
                class="aspect-square w-full rounded object-contain"
                loading="lazy"
              />
              <!-- Mock QR placeholder (pure SVG, no network needed) -->
              <svg
                v-else
                class="aspect-square w-full rounded"
                viewBox="0 0 10 10"
                preserveAspectRatio="xMidYMid meet"
                aria-hidden="true"
              >
                <rect width="10" height="10" fill="#ffffff" />
                <g fill="#111827">
                  <!-- three position markers (7x7 cells scaled to 3) -->
                  <rect x="0" y="0" width="3" height="3" />
                  <rect x="0.5" y="0.5" width="2" height="2" fill="#ffffff" />
                  <rect x="1" y="1" width="1" height="1" />
                  <rect x="7" y="0" width="3" height="3" />
                  <rect x="7.5" y="0.5" width="2" height="2" fill="#ffffff" />
                  <rect x="8" y="1" width="1" height="1" />
                  <rect x="0" y="7" width="3" height="3" />
                  <rect x="0.5" y="7.5" width="2" height="2" fill="#ffffff" />
                  <rect x="1" y="8" width="1" height="1" />
                  <!-- random-looking data modules; deterministic so no layout shift -->
                  <rect x="4" y="0" width="1" height="1" /><rect x="5" y="1" width="1" height="1" />
                  <rect x="6" y="2" width="1" height="1" /><rect x="4" y="3" width="1" height="1" />
                  <rect x="5" y="4" width="1" height="1" /><rect x="3" y="4" width="1" height="1" />
                  <rect x="6" y="4" width="1" height="1" /><rect x="2" y="5" width="1" height="1" />
                  <rect x="4" y="5" width="1" height="1" /><rect x="7" y="5" width="1" height="1" />
                  <rect x="9" y="5" width="1" height="1" /><rect x="3" y="6" width="1" height="1" />
                  <rect x="5" y="6" width="1" height="1" /><rect x="8" y="6" width="1" height="1" />
                  <rect x="4" y="7" width="1" height="1" /><rect x="6" y="7" width="1" height="1" />
                  <rect x="9" y="7" width="1" height="1" /><rect x="4" y="8" width="1" height="1" />
                  <rect x="5" y="8" width="1" height="1" /><rect x="7" y="8" width="1" height="1" />
                  <rect x="6" y="9" width="1" height="1" /><rect x="8" y="9" width="1" height="1" />
                </g>
                <rect x="4" y="4" width="2" height="2" rx="0.3" fill="#07c160" />
              </svg>
            </div>

            <!-- Meta -->
            <div class="mt-2.5 flex items-start justify-between gap-2">
              <div class="min-w-0">
                <div class="truncate text-sm font-semibold text-gray-900 dark:text-white">
                  {{ t(role.i18nName) }}
                </div>
                <div class="truncate text-[11px] text-gray-500 dark:text-dark-400">
                  {{ t(role.i18nDesc) }}
                </div>
              </div>
              <span
                class="shrink-0 rounded-full px-1.5 py-0.5 text-[10px] font-medium"
                :class="role.chipClass"
              >
                {{ t(role.i18nChip) }}
              </span>
            </div>

            <!-- Pending hint for mock-only cards -->
            <div
              v-if="!role.src"
              class="mt-1.5 text-[10px] text-gray-400 dark:text-dark-500"
            >
              {{ t('customerSupport.mockPending') }}
            </div>
          </div>
        </div>

        <!-- Footer -->
        <div class="mt-3 flex items-center justify-between border-t border-dashed border-gray-200 pt-2.5 text-xs text-gray-500 dark:border-dark-700 dark:text-dark-400">
          <span class="inline-flex items-center gap-1.5">
            <span class="relative inline-flex h-1.5 w-1.5">
              <span class="absolute inline-flex h-full w-full animate-ping rounded-full bg-emerald-400 opacity-60" />
              <span class="relative inline-flex h-1.5 w-1.5 rounded-full bg-emerald-500" />
            </span>
            {{ t('customerSupport.hours') }}
          </span>
          <a
            v-if="docUrl"
            :href="docUrl"
            target="_blank"
            rel="noopener noreferrer"
            class="font-medium text-emerald-600 hover:text-emerald-700 dark:text-emerald-400 dark:hover:text-emerald-300"
          >
            {{ t('customerSupport.docsLink') }} →
          </a>
        </div>
      </div>
    </transition>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAppStore } from '@/stores/app'
import { sanitizeUrl } from '@/utils/url'

const { t } = useI18n()
const appStore = useAppStore()

const open = ref(false)
const wrapRef = ref<HTMLElement | null>(null)

const docUrl = computed(() => sanitizeUrl(appStore.docUrl))

type Role = {
  key: 'tech' | 'service' | 'pre_sales' | 'after_sales'
  src: string | null
  i18nName: string
  i18nDesc: string
  i18nChip: string
  chipClass: string
}

// Only `tech` has a real QR today; other three are mock placeholders until assets land.
const roles = computed<Role[]>(() => [
  {
    key: 'tech',
    src: '/qr/tech.jpg',
    i18nName: 'customerSupport.roles.tech.name',
    i18nDesc: 'customerSupport.roles.tech.desc',
    i18nChip: 'customerSupport.roles.tech.chip',
    chipClass: 'bg-blue-50 text-blue-700 dark:bg-blue-900/30 dark:text-blue-300',
  },
  {
    key: 'service',
    src: '/qr/service.jpg',
    i18nName: 'customerSupport.roles.service.name',
    i18nDesc: 'customerSupport.roles.service.desc',
    i18nChip: 'customerSupport.roles.service.chip',
    chipClass: 'bg-emerald-50 text-emerald-700 dark:bg-emerald-900/30 dark:text-emerald-300',
  },
  {
    key: 'pre_sales',
    src: '/qr/pre-sales.jpg',
    i18nName: 'customerSupport.roles.preSales.name',
    i18nDesc: 'customerSupport.roles.preSales.desc',
    i18nChip: 'customerSupport.roles.preSales.chip',
    chipClass: 'bg-amber-50 text-amber-700 dark:bg-amber-900/30 dark:text-amber-300',
  },
  {
    key: 'after_sales',
    src: '/qr/after-sales.jpg',
    i18nName: 'customerSupport.roles.afterSales.name',
    i18nDesc: 'customerSupport.roles.afterSales.desc',
    i18nChip: 'customerSupport.roles.afterSales.chip',
    chipClass: 'bg-pink-50 text-pink-700 dark:bg-pink-900/30 dark:text-pink-300',
  },
])

function toggle() { open.value = !open.value }
function close() { open.value = false }

function onDocClick(e: MouseEvent) {
  if (!open.value) return
  if (wrapRef.value && !wrapRef.value.contains(e.target as Node)) close()
}
function onKey(e: KeyboardEvent) {
  if (e.key === 'Escape') close()
}

onMounted(() => {
  document.addEventListener('click', onDocClick)
  document.addEventListener('keydown', onKey)
})
onBeforeUnmount(() => {
  document.removeEventListener('click', onDocClick)
  document.removeEventListener('keydown', onKey)
})
</script>
