<template>
  <!-- Floating bubble + panel shell -->
  <div class="pointer-events-none fixed inset-0 z-[9998]" aria-live="polite">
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
        class="pointer-events-auto fixed bottom-24 right-5 sm:right-6 origin-bottom-right
               w-[calc(100vw-2.5rem)] sm:w-[380px] max-w-[380px]
               h-[80vh] sm:h-[600px] max-h-[640px]
               rounded-2xl bg-white dark:bg-dark-900 shadow-2xl
               border border-slate-200 dark:border-dark-700
               flex flex-col overflow-hidden"
        role="dialog"
        aria-modal="false"
        :aria-label="t('support.title')"
      >
        <SupportPanel />
      </div>
    </Transition>

    <!-- Hover hot-zone (invisible; triggers expanded state) -->
    <div
      v-if="!supportStore.open"
      class="pointer-events-auto fixed bottom-0 right-0 w-32 h-32"
      aria-hidden="true"
      @mouseenter="hovered = true"
      @mouseleave="hovered = false"
    ></div>

    <!-- Bubble: expanded form (full 56px) -->
    <button
      v-if="expanded"
      type="button"
      class="pointer-events-auto group fixed bottom-5 right-5 sm:bottom-6 sm:right-6
             h-14 w-14 rounded-full shadow-xl
             bg-gradient-to-br from-primary-500 to-primary-700
             text-white grid place-items-center
             hover:scale-105 active:scale-95 transition-transform
             focus:outline-none focus-visible:ring-4 focus-visible:ring-primary-500/30"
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
      class="pointer-events-auto fixed bottom-0 right-5 sm:right-6
             h-1.5 w-12 rounded-t-full
             bg-gradient-to-r from-primary-400 to-primary-600
             shadow-[0_-2px_8px_rgba(20,184,166,0.35)]
             hover:h-2 transition-all
             focus:outline-none focus-visible:ring-2 focus-visible:ring-primary-500/30"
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
import { useSupportStore } from '@/stores/support'
import { useAuthStore } from '@/stores/auth'
import Icon from '@/components/icons/Icon.vue'
import SupportPanel from './SupportPanel.vue'

const { t } = useI18n()
const supportStore = useSupportStore()
const authStore = useAuthStore()

// Hover state for the bottom-right 128×128 hot-zone.
const hovered = ref(false)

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

onMounted(() => {
  supportStore.refreshAgentStatus()
})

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
onMounted(() => window.addEventListener('keydown', onKeydown))
onBeforeUnmount(() => window.removeEventListener('keydown', onKeydown))
</script>
