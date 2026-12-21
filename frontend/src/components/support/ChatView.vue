<template>
  <div class="flex-1 min-h-0 flex flex-col">
    <!-- Not logged in hint -->
    <div v-if="!isAuthenticated" class="flex-1 grid place-items-center p-6 text-center text-sm text-slate-500 dark:text-dark-300">
      <div>
        <div class="text-5xl mb-3">🔒</div>
        <p class="mb-3">{{ t('support.chat.loginRequired') }}</p>
        <RouterLink
          to="/login"
          class="inline-block px-4 py-2 rounded-lg bg-primary-500 hover:bg-primary-600 text-white text-sm font-medium"
        >
          {{ t('support.chat.goLogin') }}
        </RouterLink>
      </div>
    </div>

    <template v-else>
      <!-- Status bar -->
      <div
        v-if="chat.status.value === 'connecting' || chat.status.value === 'closed' || chat.status.value === 'error'"
        class="flex-shrink-0 px-3 py-1.5 text-xs flex items-center justify-between"
        :class="chat.status.value === 'error' ? 'bg-red-50 text-red-700 dark:bg-red-900/20 dark:text-red-300'
              : 'bg-amber-50 text-amber-700 dark:bg-amber-900/20 dark:text-amber-300'"
      >
        <span>{{ statusText }}</span>
        <button v-if="chat.status.value !== 'connecting'" type="button" class="underline hover:no-underline" @click="chat.connect()">
          {{ t('support.chat.reconnect') }}
        </button>
      </div>

      <!-- Messages -->
      <div
        ref="scrollRef"
        class="flex-1 overflow-y-auto p-3 sm:p-4 space-y-3"
        style="background-image: radial-gradient(circle, rgba(148,163,184,.08) 1px, transparent 1px); background-size: 14px 14px;"
      >
        <div v-if="chat.messages.value.length === 0 && chat.status.value === 'connecting'" class="h-full grid place-items-center">
          <div class="flex gap-1">
            <span class="h-2 w-2 rounded-full bg-primary-500 animate-bounce"></span>
            <span class="h-2 w-2 rounded-full bg-primary-500 animate-bounce" style="animation-delay:150ms"></span>
            <span class="h-2 w-2 rounded-full bg-primary-500 animate-bounce" style="animation-delay:300ms"></span>
          </div>
        </div>

        <!-- Date divider -->
        <div v-if="chat.messages.value.length > 0" class="flex justify-center">
          <span class="text-xs text-slate-400 bg-white/70 dark:bg-dark-800/70 backdrop-blur px-3 py-1 rounded-full">
            {{ t('support.chat.today') }}
          </span>
        </div>

        <MessageBubble
          v-for="(msg, i) in chat.messages.value"
          :key="msg.msg_id + ':' + i"
          :message="msg"
        />

        <!-- Quick replies (only when very start) -->
        <div v-if="showQuickReplies" class="flex flex-wrap gap-2 pl-9">
          <button
            v-for="qr in chat.quickReplies.value"
            :key="qr.faq_id"
            type="button"
            class="px-3 py-1.5 text-xs rounded-full bg-white dark:bg-dark-800
                   border border-primary-200 dark:border-primary-700/40
                   text-primary-700 dark:text-primary-300
                   hover:bg-primary-50 dark:hover:bg-primary-900/20 transition"
            @click="chat.pickQuickReply(qr.faq_id)"
          >
            {{ qr.label }}
          </button>
          <button
            type="button"
            class="px-3 py-1.5 text-xs rounded-full bg-white dark:bg-dark-800
                   border border-amber-200 dark:border-amber-700/40
                   text-amber-700 dark:text-amber-300
                   hover:bg-amber-50 dark:hover:bg-amber-900/20 transition"
            @click="chat.requestHuman()"
          >
            {{ t('support.chat.transferHuman') }}
          </button>
        </div>

        <!-- Typing indicator -->
        <div v-if="chat.typing.value" class="flex gap-2">
          <div class="h-7 w-7 rounded-full bg-primary-100 dark:bg-primary-900/40 grid place-items-center text-xs">🤖</div>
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
          class="flex items-end gap-2 rounded-xl border border-slate-300 dark:border-dark-700
                 bg-slate-50 dark:bg-dark-800 px-2 py-1.5
                 focus-within:border-primary-500 focus-within:ring-2 focus-within:ring-primary-500/20"
        >
          <label class="p-1.5 text-slate-400 hover:text-primary-500 cursor-pointer" :title="t('support.chat.upload')">
            <Icon name="upload" size="md" />
            <input type="file" accept="image/*" class="hidden" @change="onUpload" />
          </label>
          <textarea
            ref="inputRef"
            v-model="input"
            rows="1"
            class="flex-1 bg-transparent resize-none text-sm outline-none py-1.5 max-h-32 text-slate-900 dark:text-dark-50"
            :placeholder="t('support.chat.placeholder')"
            @input="onInput"
            @keydown.enter.exact.prevent="send"
            @keydown.shift.enter="onInput"
          ></textarea>
          <button
            type="button"
            class="h-8 w-8 grid place-items-center rounded-lg bg-primary-500 hover:bg-primary-600 text-white
                   disabled:opacity-50 disabled:cursor-not-allowed transition"
            :disabled="!canSend"
            @click="send"
            :aria-label="t('support.chat.send')"
          >
            <Icon name="arrowRight" size="sm" />
          </button>
        </div>
        <p class="mt-1 px-1 text-[10px] text-slate-400">{{ t('support.chat.footerHint') }}</p>
      </div>
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onActivated, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAuthStore } from '@/stores/auth'
import { useSupportStore } from '@/stores/support'
import { useAppStore } from '@/stores/app'
import { useSupportChat } from '@/composables/useSupportChat'
import { supportAPI } from '@/api/support'
import Icon from '@/components/icons/Icon.vue'
import MessageBubble from './MessageBubble.vue'

const { t } = useI18n()
const authStore = useAuthStore()
const supportStore = useSupportStore()
const appStore = useAppStore()
const chat = useSupportChat()

const isAuthenticated = computed(() => authStore.isAuthenticated)
const input = ref('')
const inputRef = ref<HTMLTextAreaElement | null>(null)
const scrollRef = ref<HTMLDivElement | null>(null)

const canSend = computed(() => input.value.trim().length > 0 && chat.isConnected.value)

const showQuickReplies = computed(
  () => chat.quickReplies.value.length > 0 && chat.messages.value.filter((m) => m.from === 'me').length === 0
)

const statusText = computed(() => {
  switch (chat.status.value) {
    case 'connecting':
      return t('support.chat.connecting')
    case 'closed':
      return t('support.chat.disconnected')
    case 'error':
      return t('support.chat.connectionError')
    default:
      return ''
  }
})

function scrollToBottom() {
  nextTick(() => {
    if (scrollRef.value) scrollRef.value.scrollTop = scrollRef.value.scrollHeight
  })
}

let typingTimer: ReturnType<typeof setTimeout> | null = null
function onInput() {
  autoResize()
  chat.notifyTyping(true)
  if (typingTimer) clearTimeout(typingTimer)
  typingTimer = setTimeout(() => chat.notifyTyping(false), 1500)
}

function autoResize() {
  const el = inputRef.value
  if (!el) return
  el.style.height = 'auto'
  el.style.height = Math.min(el.scrollHeight, 128) + 'px'
}

function send() {
  if (!canSend.value) return
  chat.sendText(input.value)
  input.value = ''
  nextTick(autoResize)
}

async function onUpload(ev: Event) {
  const input = ev.target as HTMLInputElement
  const file = input.files?.[0]
  if (!file) return
  try {
    const res = await supportAPI.upload(file, 'chat')
    chat.sendText('', res.url, 'image')
  } catch {
    appStore.showToast('error', t('support.feedback.uploadFailed'))
  }
  input.value = ''
}

// Connect when view mounts; also mark read when panel is open
onMounted(() => {
  if (isAuthenticated.value) chat.connect()
})

onActivated(() => {
  if (isAuthenticated.value && !chat.isConnected.value) chat.connect()
  chat.markRead()
})

watch(
  () => chat.messages.value.length,
  () => {
    scrollToBottom()
    if (supportStore.open && supportStore.activeTab === 'chat') {
      chat.markRead()
    } else {
      supportStore.unreadChat = chat.unread.value
    }
  }
)

watch(
  () => supportStore.activeTab,
  (tab) => {
    if (tab === 'chat') chat.markRead()
  }
)
</script>
