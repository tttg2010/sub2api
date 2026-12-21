<template>
  <!-- System -->
  <div v-if="message.from === 'system'" class="flex justify-center">
    <span class="text-xs text-slate-500 dark:text-dark-400 bg-slate-100/80 dark:bg-dark-800/80 backdrop-blur px-3 py-1 rounded-full">
      {{ message.content }}
    </span>
  </div>

  <!-- Me -->
  <div v-else-if="message.from === 'me'" class="flex flex-col items-end gap-0.5">
    <div
      class="max-w-[80%] px-3 py-2 rounded-2xl rounded-tr-sm text-white text-sm shadow-sm
             bg-gradient-to-br from-primary-500 to-primary-600"
    >
      <img
        v-if="message.kind === 'image' && message.attachment_url"
        :src="message.attachment_url"
        class="rounded-lg max-w-full"
        alt="attachment"
      />
      <span v-if="message.content" class="whitespace-pre-wrap break-words">{{ message.content }}</span>
    </div>
    <span class="text-[10px] text-slate-400 pr-1">
      {{ time }} ·
      <span v-if="message.status === 'sending'">{{ t('support.chat.sending') }}</span>
      <span v-else-if="message.status === 'failed'" class="text-red-500">{{ t('support.chat.failed') }}</span>
      <span v-else>{{ t('support.chat.delivered') }}</span>
    </span>
  </div>

  <!-- Bot / Staff -->
  <div v-else class="flex gap-2">
    <div
      class="h-7 w-7 rounded-full flex-shrink-0 grid place-items-center text-xs text-white font-bold"
      :class="message.from === 'staff'
        ? 'bg-gradient-to-br from-amber-400 to-orange-500'
        : 'bg-primary-100 dark:bg-primary-900/40 text-primary-700 dark:text-primary-300'"
    >
      <template v-if="message.from === 'staff'">
        {{ (message.staff_name ?? 'S').charAt(0).toUpperCase() }}
      </template>
      <template v-else>🤖</template>
    </div>
    <div class="max-w-[80%]">
      <p v-if="message.from === 'staff' && message.staff_name" class="text-[10px] text-slate-400 mb-1">
        {{ message.staff_name }} · {{ t('support.feedback.staff') }}
      </p>
      <div class="px-3 py-2 rounded-2xl rounded-tl-sm bg-white dark:bg-dark-800 text-sm shadow-sm border border-slate-100 dark:border-dark-700 text-slate-700 dark:text-dark-100">
        <img
          v-if="message.kind === 'image' && message.attachment_url"
          :src="message.attachment_url"
          class="rounded-lg max-w-full"
          alt="attachment"
        />
        <span v-if="message.content" class="whitespace-pre-wrap break-words">{{ message.content }}</span>
      </div>
      <span class="text-[10px] text-slate-400 pl-1 mt-0.5 inline-block">{{ time }}</span>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { ChatMessage } from '@/composables/useSupportChat'

const props = defineProps<{ message: ChatMessage }>()
const { t } = useI18n()

const time = computed(() => {
  const d = new Date(props.message.ts)
  return d.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })
})
</script>
