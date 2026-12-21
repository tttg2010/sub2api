<template>
  <div v-if="!detail" class="flex-1 grid place-items-center text-center text-sm text-slate-400">
    <div>
      <div class="text-5xl mb-3">💬</div>
      <p>{{ t('admin.support.chat.pickSession') }}</p>
    </div>
  </div>
  <div v-else class="flex-1 min-h-0 flex flex-col">
    <!-- Header -->
    <div class="flex-shrink-0 px-4 py-3 border-b border-slate-200 dark:border-dark-800 bg-white dark:bg-dark-900 flex items-center justify-between gap-3 flex-wrap">
      <div class="min-w-0 flex items-center gap-3">
        <div class="h-9 w-9 rounded-full bg-primary-100 dark:bg-primary-900/40 grid place-items-center text-sm font-semibold text-primary-700 dark:text-primary-300 flex-shrink-0">
          {{ (detail.user.display || detail.user.email).charAt(0).toUpperCase() }}
        </div>
        <div class="min-w-0">
          <p class="text-sm font-semibold text-slate-800 dark:text-dark-100 truncate">
            {{ detail.user.display || detail.user.email }}
          </p>
          <p class="text-xs text-slate-500 dark:text-dark-400 truncate">
            {{ detail.user.email }} · ID #{{ detail.user.id }}
          </p>
        </div>
      </div>
      <div class="flex items-center gap-2 flex-wrap">
        <span
          class="text-xs px-2 py-0.5 rounded-full"
          :class="detail.state === 'waiting'
            ? 'bg-amber-100 text-amber-700 dark:bg-amber-900/30 dark:text-amber-300'
            : detail.state === 'active'
              ? 'bg-green-100 text-green-700 dark:bg-green-900/30 dark:text-green-300'
              : 'bg-slate-100 text-slate-500 dark:bg-dark-800 dark:text-dark-400'"
        >
          {{ t('admin.support.chat.state.' + detail.state) }}
        </span>
        <button
          v-if="detail.state === 'waiting'"
          type="button"
          class="btn btn-primary btn-sm"
          :disabled="claiming"
          @click="onClaim"
        >
          <Icon name="userPlus" size="sm" />
          {{ t('admin.support.chat.claim') }}
        </button>
        <button
          v-if="detail.state === 'active'"
          type="button"
          class="btn btn-ghost btn-sm"
          @click="$emit('transfer', detail.session_id)"
        >
          <Icon name="swap" size="sm" />
          {{ t('admin.support.chat.transfer') }}
        </button>
        <button
          v-if="detail.state !== 'closed'"
          type="button"
          class="btn btn-ghost btn-sm"
          :disabled="closing"
          @click="onClose"
        >
          <Icon name="xCircle" size="sm" />
          {{ t('admin.support.chat.closeSession') }}
        </button>
      </div>
    </div>

    <!-- Messages -->
    <div
      ref="scrollRef"
      class="flex-1 overflow-y-auto p-4 space-y-3 bg-slate-50/50 dark:bg-dark-950/30"
      style="background-image: radial-gradient(circle, rgba(148,163,184,.06) 1px, transparent 1px); background-size: 14px 14px;"
    >
      <div v-if="detail.messages.length === 0" class="h-full grid place-items-center text-sm text-slate-400">
        {{ t('admin.support.chat.empty') }}
      </div>
      <template v-for="(msg, i) in detail.messages" :key="msg.msg_id + ':' + i">
        <!-- System -->
        <div v-if="msg.from === 'system'" class="flex justify-center">
          <span class="text-xs text-slate-500 bg-slate-100/80 dark:bg-dark-800/80 px-3 py-1 rounded-full">
            {{ msg.content }}
          </span>
        </div>
        <!-- Staff (me or colleague) -->
        <div v-else-if="msg.from === 'staff' || msg.from === 'bot'" class="flex justify-end gap-2">
          <div class="max-w-[75%] flex flex-col items-end">
            <p class="text-[10px] text-slate-400 mb-1 px-1">
              {{ msg.from === 'bot' ? t('admin.support.chat.fromBot') : (msg.staff_name || t('support.feedback.staff')) }}
              · {{ formatTime(msg.ts) }}
            </p>
            <div class="px-3 py-2 rounded-2xl rounded-tr-sm bg-gradient-to-br from-primary-500 to-primary-600 text-white text-sm shadow-sm">
              <img v-if="msg.kind === 'image' && msg.attachment_url" :src="msg.attachment_url" class="rounded-lg max-w-full mb-1" />
              <span v-if="msg.content" class="whitespace-pre-wrap break-words">{{ msg.content }}</span>
            </div>
          </div>
        </div>
        <!-- User -->
        <div v-else class="flex gap-2">
          <div class="h-7 w-7 rounded-full bg-amber-100 dark:bg-amber-900/30 grid place-items-center text-xs text-amber-700 dark:text-amber-300 font-bold flex-shrink-0">
            {{ (detail.user.display || detail.user.email).charAt(0).toUpperCase() }}
          </div>
          <div class="max-w-[75%]">
            <p class="text-[10px] text-slate-400 mb-1 px-1">
              {{ detail.user.display || detail.user.email }} · {{ formatTime(msg.ts) }}
            </p>
            <div class="px-3 py-2 rounded-2xl rounded-tl-sm bg-white dark:bg-dark-800 text-sm shadow-sm border border-slate-100 dark:border-dark-700 text-slate-700 dark:text-dark-100">
              <img v-if="msg.kind === 'image' && msg.attachment_url" :src="msg.attachment_url" class="rounded-lg max-w-full mb-1" />
              <span v-if="msg.content" class="whitespace-pre-wrap break-words">{{ msg.content }}</span>
            </div>
          </div>
        </div>
      </template>

      <!-- Typing (user side) -->
      <div v-if="userTyping" class="flex gap-2">
        <div class="h-7 w-7 rounded-full bg-amber-100 dark:bg-amber-900/30 flex-shrink-0"></div>
        <div class="px-4 py-3 rounded-2xl rounded-tl-sm bg-white dark:bg-dark-800 shadow-sm border border-slate-100 dark:border-dark-700">
          <div class="flex gap-1">
            <span class="h-2 w-2 rounded-full bg-slate-400 animate-bounce"></span>
            <span class="h-2 w-2 rounded-full bg-slate-400 animate-bounce" style="animation-delay:150ms"></span>
            <span class="h-2 w-2 rounded-full bg-slate-400 animate-bounce" style="animation-delay:300ms"></span>
          </div>
        </div>
      </div>
    </div>

    <!-- Composer -->
    <div class="flex-shrink-0 px-3 py-3 border-t border-slate-200 dark:border-dark-800 bg-white dark:bg-dark-900">
      <div
        class="flex items-end gap-2 rounded-xl border border-slate-300 dark:border-dark-700 bg-slate-50 dark:bg-dark-800 px-2 py-1.5"
        :class="{ 'opacity-60': !canSend }"
      >
        <textarea
          v-model="input"
          rows="1"
          class="flex-1 bg-transparent resize-none text-sm outline-none py-1.5 max-h-32 text-slate-900 dark:text-dark-50"
          :placeholder="placeholder"
          :disabled="detail.state === 'closed'"
          @input="onInput"
          @keydown.enter.exact.prevent="send"
        ></textarea>
        <button
          type="button"
          class="h-8 w-8 grid place-items-center rounded-lg bg-primary-500 hover:bg-primary-600 text-white disabled:opacity-50 disabled:cursor-not-allowed transition"
          :disabled="!canSend"
          @click="send"
        >
          <Icon name="arrowRight" size="sm" />
        </button>
      </div>
      <p class="mt-1 px-1 text-[10px] text-slate-400">
        {{ t('admin.support.chat.composerHint') }}
      </p>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAdminSupportChatStore } from '@/stores/adminSupportChat'
import { useAppStore } from '@/stores/app'
import Icon from '@/components/icons/Icon.vue'

const props = defineProps<{
  sendFn: (sessionId: string, content: string) => boolean
  typingFn: (sessionId: string, typing: boolean) => void
  connected: boolean
}>()

defineEmits<{
  (e: 'transfer', sessionId: string): void
}>()

const { t } = useI18n()
const store = useAdminSupportChatStore()
const appStore = useAppStore()

const detail = computed(() => store.currentDetail)
const input = ref('')
const scrollRef = ref<HTMLDivElement | null>(null)
const claiming = ref(false)
const closing = ref(false)

const userTyping = computed(() =>
  detail.value ? Boolean(store.typingByUser[detail.value.session_id]) : false
)

const canSend = computed(() => {
  if (!detail.value || detail.value.state === 'closed') return false
  if (!props.connected) return false
  return input.value.trim().length > 0
})

const placeholder = computed(() => {
  if (!detail.value) return ''
  if (detail.value.state === 'closed') return t('admin.support.chat.closedPlaceholder')
  if (!props.connected) return t('admin.support.chat.disconnectedPlaceholder')
  return t('admin.support.chat.placeholder')
})

let typingTimer: ReturnType<typeof setTimeout> | null = null
function onInput() {
  if (!detail.value) return
  props.typingFn(detail.value.session_id, true)
  if (typingTimer) clearTimeout(typingTimer)
  typingTimer = setTimeout(() => {
    if (detail.value) props.typingFn(detail.value.session_id, false)
  }, 1500)
}

function send() {
  if (!detail.value || !canSend.value) return
  const content = input.value.trim()
  const ok = props.sendFn(detail.value.session_id, content)
  if (!ok) {
    appStore.showToast('error', t('admin.support.chat.sendFailed'))
    return
  }
  input.value = ''
}

async function onClaim() {
  if (!detail.value) return
  claiming.value = true
  try {
    await store.claim(detail.value.session_id)
    appStore.showToast('success', t('admin.support.chat.claimed'))
    await store.selectSession(detail.value.session_id)
  } catch (e: any) {
    appStore.showToast('error', e?.response?.data?.error?.message ?? t('admin.support.chat.claimFailed'))
  } finally {
    claiming.value = false
  }
}

async function onClose() {
  if (!detail.value) return
  if (!confirm(t('admin.support.chat.confirmClose'))) return
  closing.value = true
  try {
    await store.close(detail.value.session_id)
    appStore.showToast('success', t('admin.support.chat.closed'))
  } catch (e: any) {
    appStore.showToast('error', e?.response?.data?.error?.message ?? t('admin.support.chat.closeFailed'))
  } finally {
    closing.value = false
  }
}

function formatTime(iso: string) {
  return new Date(iso).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })
}

watch(
  () => detail.value?.messages.length,
  () => {
    nextTick(() => {
      if (scrollRef.value) scrollRef.value.scrollTop = scrollRef.value.scrollHeight
    })
  }
)
</script>
