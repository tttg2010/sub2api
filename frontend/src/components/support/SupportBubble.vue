<template>
  <!-- Floating bubble + panel shell -->
  <div class="pointer-events-none fixed inset-0 z-[9998] support-bubble-root" data-support-widget aria-live="polite">
    <!-- Panel -->
    <Transition
      enter-active-class="transition ease-out duration-200"
      enter-from-class="opacity-0 translate-y-4 scale-95"
      enter-to-class="opacity-100 translate-y-0 scale-100"
      leave-active-class="transition ease-in duration-150"
      leave-from-class="opacity-100 translate-y-0 scale-100"
      leave-to-class="opacity-0 translate-y-4 scale-95"
    >
      <div
        v-if="supportStore.open"
        class="pointer-events-auto fixed right-5 sm:right-6 origin-bottom-right
               w-[calc(100vw-2.5rem)] sm:w-[380px] max-w-[380px]
               h-[80vh] sm:h-[600px] max-h-[640px]
               rounded-2xl bg-white dark:bg-dark-900 shadow-2xl
               border border-slate-200 dark:border-dark-700
               flex flex-col overflow-hidden"
        :style="{ bottom: (24 + liftPx) + 'px' }"
        role="dialog"
        aria-modal="false"
        :aria-label="t('support.title')"
      >
        <SupportPanel />
      </div>
    </Transition>

    <!-- Hover hot-zone (invisible; triggers expanded state). Moves up with lift. -->
    <div
      v-if="!supportStore.open"
      class="pointer-events-auto fixed right-0 w-32 h-32"
      :style="{ bottom: liftPx + 'px' }"
      aria-hidden="true"
      @mouseenter="hovered = true"
      @mouseleave="hovered = false"
    ></div>

    <!-- Bubble: expanded form (full 56px) -->
    <button
      v-if="expanded"
      type="button"
      class="pointer-events-auto group fixed right-5 sm:right-6
             h-14 w-14 rounded-full shadow-xl
             bg-gradient-to-br from-primary-500 to-primary-700
             text-white grid place-items-center
             hover:scale-105 active:scale-95 transition-all duration-200
             focus:outline-none focus-visible:ring-4 focus-visible:ring-primary-500/30"
      :style="{ bottom: (20 + liftPx) + 'px' }"
      :aria-label="t('support.toggle')"
      @click="toggle"
      @mouseenter="hovered = true"
      @mouseleave="hovered = false"
    >
      <!-- Hover tooltip -->
      <span
        v-if="!supportStore.open"
        class="absolute right-full mr-3 whitespace-nowrap
               opacity-0 group-hover:opacity-100 translate-x-1 group-hover:translate-x-0
               transition-all duration-200
               rounded-xl bg-white dark:bg-dark-800 shadow-lg
               border border-slate-200 dark:border-dark-700
               px-3 py-1.5 text-sm text-slate-700 dark:text-dark-100"
      >
        {{ t('support.cta') }}
      </span>

      <!-- Pulse ring (only when idle & there's unread) -->
      <span
        v-if="!supportStore.open && supportStore.totalUnread > 0"
        class="absolute inset-0 rounded-full bg-primary-500/40 animate-ping"
      ></span>

      <!-- Icon: chat / close -->
      <Transition
        enter-active-class="transition ease-out duration-150"
        enter-from-class="opacity-0 rotate-45"
        enter-to-class="opacity-100 rotate-0"
        leave-active-class="transition ease-in duration-100 absolute"
        leave-from-class="opacity-100 rotate-0"
        leave-to-class="opacity-0 -rotate-45"
        mode="out-in"
      >
        <Icon v-if="!supportStore.open" key="chat" name="chatBubble" size="lg" />
        <Icon v-else key="close" name="x" size="lg" />
      </Transition>

      <!-- Unread badge -->
      <span
        v-if="!supportStore.open && supportStore.totalUnread > 0"
        class="absolute -top-1 -right-1 h-5 min-w-[1.25rem] px-1 rounded-full
               bg-red-500 text-white text-[10px] font-bold grid place-items-center
               ring-2 ring-white dark:ring-dark-900"
      >
        {{ supportStore.totalUnread > 99 ? '99+' : supportStore.totalUnread }}
      </span>
    </button>

    <!-- Bubble: collapsed thin tab (default idle state, non-obtrusive) -->
    <button
      v-else
      type="button"
      class="pointer-events-auto fixed right-5 sm:right-6
             h-1.5 w-12 rounded-t-full
             bg-gradient-to-r from-primary-400 to-primary-600
             shadow-[0_-2px_8px_rgba(20,184,166,0.35)]
             hover:h-2 transition-all duration-200
             focus:outline-none focus-visible:ring-2 focus-visible:ring-primary-500/30"
      :style="{ bottom: liftPx + 'px' }"
      :aria-label="t('support.toggle')"
      :title="t('support.cta')"
      @click="toggle"
      @mouseenter="hovered = true"
      @focus="hovered = true"
      @blur="hovered = false"
    ></button>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { useSupportStore } from '@/stores/support'
import { useAuthStore } from '@/stores/auth'
import Icon from '@/components/icons/Icon.vue'
import SupportPanel from './SupportPanel.vue'

const { t } = useI18n()
const supportStore = useSupportStore()
const authStore = useAuthStore()
const route = useRoute()

// Hover state for the bottom-right 128×128 hot-zone.
const hovered = ref(false)

// --- Auto-lift: detect any interactive element in the bottom-right 240×240
// viewport corner; if so, lift the bubble above it so it never covers a
// submit button, pagination arrow, or toolbar action.
const liftPx = ref(0)
const LIFT_AMOUNT = 72           // how high to jump when there is an obstacle
const DETECT_SIZE = 240          // px from the bottom-right corner to scan
const REST_RIGHT_INSET = 40      // ignore the exact column reserved for the bubble itself
const MIN_LIFT_INTERVAL_MS = 250 // throttle

let lastRunAt = 0
let scheduled = false

function scheduleMeasure(immediate = false) {
  const now = Date.now()
  if (immediate || now - lastRunAt >= MIN_LIFT_INTERVAL_MS) {
    lastRunAt = now
    measure()
    return
  }
  if (!scheduled) {
    scheduled = true
    setTimeout(() => {
      scheduled = false
      lastRunAt = Date.now()
      measure()
    }, MIN_LIFT_INTERVAL_MS - (now - lastRunAt))
  }
}

function elementHits(el: Element): boolean {
  if (!el || !(el instanceof HTMLElement)) return false
  // Skip anything from the support widget itself.
  if (el.closest('[data-support-widget], .support-bubble-root')) return false
  const r = el.getBoundingClientRect()
  if (r.width === 0 || r.height === 0) return false
  const vw = window.innerWidth
  const vh = window.innerHeight
  // Zone: bottom-right corner, excluding the thin column where the bubble lives.
  const zoneLeft = vw - DETECT_SIZE
  const zoneTop = vh - DETECT_SIZE
  const zoneRight = vw - REST_RIGHT_INSET
  const zoneBottom = vh
  const hitH = r.right > zoneLeft && r.left < zoneRight
  const hitV = r.bottom > zoneTop && r.top < zoneBottom
  return hitH && hitV
}

function measure() {
  // While the panel is open the panel itself reserves the space; no need to lift extra.
  if (supportStore.open) {
    if (liftPx.value !== 0) liftPx.value = 0
    return
  }
  const vw = window.innerWidth
  const vh = window.innerHeight
  // Sample a point near the would-be bubble position to find the top-most
  // interactive element behind it.
  const sampleX = vw - 48
  const sampleY = vh - 36
  const stack = (document.elementsFromPoint?.(sampleX, sampleY) ?? []) as Element[]
  let hit = stack.some(elementHits)
  if (!hit) {
    // Also check a wider point further left (for pagination arrows that sit
    // more inward from the viewport edge).
    const stack2 = (document.elementsFromPoint?.(vw - 140, vh - 40) ?? []) as Element[]
    hit = stack2.some(elementHits)
  }
  const target = hit ? LIFT_AMOUNT : 0
  if (liftPx.value !== target) liftPx.value = target
}

// Expanded = full 56px bubble. Shown when:
//   • panel is open (so the user has the close affordance), OR
//   • hovering near bottom-right, OR
//   • there is unread content worth announcing.
const expanded = computed(() => {
  return (
    supportStore.open ||
    hovered.value ||
    supportStore.totalUnread > 0
  )
})

function toggle() {
  supportStore.togglePanel()
}

// --- Lifecycle wiring ---
let observer: MutationObserver | null = null
let scrollListener: (() => void) | null = null
let resizeListener: (() => void) | null = null

onMounted(() => {
  supportStore.refreshAgentStatus()
  scheduleMeasure(true)

  // Re-measure on DOM changes anywhere in body (child additions/removals).
  observer = new MutationObserver(() => scheduleMeasure())
  observer.observe(document.body, { childList: true, subtree: true })

  scrollListener = () => scheduleMeasure()
  resizeListener = () => scheduleMeasure(true)
  window.addEventListener('scroll', scrollListener, { passive: true, capture: true })
  window.addEventListener('resize', resizeListener)

  window.addEventListener('keydown', onKeydown)
})

onBeforeUnmount(() => {
  observer?.disconnect()
  if (scrollListener) window.removeEventListener('scroll', scrollListener, { capture: true } as any)
  if (resizeListener) window.removeEventListener('resize', resizeListener)
  window.removeEventListener('keydown', onKeydown)
})

// Re-measure when route changes (page content wholly swapped).
watch(
  () => route.fullPath,
  () => {
    // Wait a tick for the new view to render.
    setTimeout(() => scheduleMeasure(true), 50)
  }
)

// Re-measure when the panel is opened/closed (changes the required clearance).
watch(() => supportStore.open, () => scheduleMeasure(true))

// Refresh my feedback count when authenticated
watch(
  () => authStore.isAuthenticated,
  (authed) => {
    if (authed) supportStore.refreshMyFeedback()
  },
  { immediate: true }
)

// Esc closes panel
function onKeydown(ev: KeyboardEvent) {
  if (ev.key === 'Escape' && supportStore.open) {
    supportStore.closePanel()
  }
}
</script>
