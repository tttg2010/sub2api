<template>
  <form class="flex-1 min-h-0 flex flex-col" @submit.prevent="submit">
    <div class="flex-1 overflow-y-auto p-4 sm:p-5 space-y-4">
      <!-- Type -->
      <div>
        <label class="block text-xs font-medium text-slate-600 dark:text-dark-400 mb-2">
          {{ t('support.feedback.typeLabel') }} <span class="text-red-500">*</span>
        </label>
        <div class="grid grid-cols-2 gap-2">
          <button
            v-for="opt in typeOptions"
            :key="opt.value"
            type="button"
            class="py-2 px-3 text-sm rounded-lg border-2 transition text-left"
            :class="form.type === opt.value
              ? 'border-primary-500 bg-primary-50 dark:bg-primary-900/20 text-primary-700 dark:text-primary-300 font-medium'
              : 'border-slate-200 dark:border-dark-700 hover:border-primary-400'"
            @click="form.type = opt.value"
          >
            <span class="mr-1">{{ opt.icon }}</span>{{ opt.label }}
          </button>
        </div>
      </div>

      <!-- Title -->
      <div>
        <label class="block text-xs font-medium text-slate-600 dark:text-dark-400 mb-2">
          {{ t('support.feedback.titleLabel') }} <span class="text-red-500">*</span>
        </label>
        <input
          v-model="form.title"
          type="text"
          maxlength="80"
          :placeholder="t('support.feedback.titlePlaceholder')"
          class="w-full px-3 py-2 text-sm rounded-lg border border-slate-300 dark:border-dark-700
                 bg-white dark:bg-dark-800 text-slate-900 dark:text-dark-50
                 focus:outline-none focus:ring-2 focus:ring-primary-500/30 focus:border-primary-500"
          required
        />
      </div>

      <!-- Content -->
      <div>
        <label class="block text-xs font-medium text-slate-600 dark:text-dark-400 mb-2">
          {{ t('support.feedback.contentLabel') }} <span class="text-red-500">*</span>
        </label>
        <textarea
          v-model="form.content"
          rows="4"
          maxlength="2000"
          :placeholder="t('support.feedback.contentPlaceholder')"
          class="w-full px-3 py-2 text-sm rounded-lg border border-slate-300 dark:border-dark-700
                 bg-white dark:bg-dark-800 text-slate-900 dark:text-dark-50
                 focus:outline-none focus:ring-2 focus:ring-primary-500/30 focus:border-primary-500 resize-none"
          required
        ></textarea>
        <div class="flex justify-between items-center mt-1">
          <p class="text-xs text-slate-400">{{ t('support.feedback.metaNote') }}</p>
          <span class="text-xs text-slate-400">{{ form.content.length }}/2000</span>
        </div>
      </div>

      <!-- Email (only for anonymous) -->
      <div v-if="!isAuthenticated">
        <label class="block text-xs font-medium text-slate-600 dark:text-dark-400 mb-2">
          {{ t('support.feedback.emailLabel') }} <span class="text-red-500">*</span>
        </label>
        <input
          v-model="form.contact_email"
          type="email"
          class="w-full px-3 py-2 text-sm rounded-lg border border-slate-300 dark:border-dark-700
                 bg-white dark:bg-dark-800 text-slate-900 dark:text-dark-50
                 focus:outline-none focus:ring-2 focus:ring-primary-500/30 focus:border-primary-500"
          :placeholder="t('support.feedback.emailPlaceholder')"
          required
        />
      </div>

      <!-- Attachments -->
      <div>
        <label class="block text-xs font-medium text-slate-600 dark:text-dark-400 mb-2">
          {{ t('support.feedback.attachLabel') }}
        </label>
        <div class="flex items-center gap-2 flex-wrap">
          <div
            v-for="(att, idx) in attachments"
            :key="att.url"
            class="relative h-16 w-16 rounded-lg overflow-hidden ring-1 ring-slate-200 dark:ring-dark-700 bg-slate-100 dark:bg-dark-800"
          >
            <img :src="att.url" :alt="att.name" class="h-full w-full object-cover" />
            <button
              type="button"
              class="absolute top-0.5 right-0.5 h-5 w-5 rounded-full bg-black/60 text-white grid place-items-center"
              @click="removeAttachment(idx)"
              :aria-label="t('common.delete')"
            >
              <Icon name="x" size="xs" />
            </button>
          </div>
          <label
            v-if="attachments.length < MAX_ATTACHMENTS"
            class="h-16 w-16 rounded-lg border-2 border-dashed border-slate-300 dark:border-dark-700
                   hover:border-primary-500 text-slate-400 hover:text-primary-500
                   grid place-items-center cursor-pointer transition"
          >
            <Icon v-if="!uploading" name="plus" size="lg" />
            <LoadingSpinner v-else size="sm" />
            <input
              type="file"
              class="hidden"
              accept="image/*"
              multiple
              @change="onFileChange"
            />
          </label>
          <span v-if="attachments.length < MAX_ATTACHMENTS" class="text-xs text-slate-400">
            {{ t('support.feedback.attachHint') }}
          </span>
        </div>
      </div>

      <!-- Link to history -->
      <div v-if="isAuthenticated" class="pt-2 border-t border-slate-100 dark:border-dark-800">
        <button
          type="button"
          class="w-full text-left text-sm text-primary-600 dark:text-primary-400 hover:underline
                 flex items-center justify-between py-2"
          @click="$emit('open-history')"
        >
          <span>📋 {{ t('support.feedback.history') }} ({{ supportStore.myFeedback.length }})</span>
          <Icon name="chevronRight" size="sm" />
        </button>
      </div>
    </div>

    <!-- Footer -->
    <div class="flex-shrink-0 px-4 sm:px-5 py-3 border-t border-slate-200 dark:border-dark-800 bg-slate-50 dark:bg-dark-900/60">
      <button
        type="submit"
        class="w-full py-2.5 rounded-lg bg-gradient-to-r from-primary-500 to-primary-600
               hover:from-primary-600 hover:to-primary-700 text-white text-sm font-medium shadow-sm
               disabled:opacity-60 disabled:cursor-not-allowed transition"
        :disabled="!canSubmit || submitting"
      >
        <span v-if="submitting">{{ t('common.submitting') }}</span>
        <span v-else>{{ t('support.feedback.submit') }}</span>
      </button>
    </div>
  </form>
</template>

<script setup lang="ts">
import { computed, reactive, ref, onBeforeUnmount } from 'vue'
import { useI18n } from 'vue-i18n'
import { supportAPI, type FeedbackType, type UploadResult } from '@/api/support'
import { useSupportStore } from '@/stores/support'
import { useAuthStore } from '@/stores/auth'
import { useAppStore } from '@/stores/app'
import Icon from '@/components/icons/Icon.vue'
import LoadingSpinner from '@/components/common/LoadingSpinner.vue'

const emit = defineEmits<{
  (e: 'submitted'): void
  (e: 'open-history'): void
}>()

const { t, locale } = useI18n()
const supportStore = useSupportStore()
const authStore = useAuthStore()
const appStore = useAppStore()

const MAX_ATTACHMENTS = 4

const isAuthenticated = computed(() => authStore.isAuthenticated)

const form = reactive({
  type: 'bug' as FeedbackType,
  title: '',
  content: '',
  contact_email: ''
})

const attachments = ref<UploadResult[]>([])
const uploading = ref(false)
const submitting = ref(false)

const typeOptions = computed(() => [
  { value: 'bug' as FeedbackType, icon: '🐛', label: t('support.feedback.types.bug') },
  { value: 'feature' as FeedbackType, icon: '💡', label: t('support.feedback.types.feature') },
  { value: 'performance' as FeedbackType, icon: '⚡', label: t('support.feedback.types.performance') },
  { value: 'other' as FeedbackType, icon: '❓', label: t('support.feedback.types.other') }
])

const canSubmit = computed(() => {
  if (!form.title.trim() || !form.content.trim()) return false
  if (!isAuthenticated.value && !form.contact_email.trim()) return false
  return true
})

async function uploadFiles(files: File[]) {
  uploading.value = true
  try {
    for (const file of files) {
      if (attachments.value.length >= MAX_ATTACHMENTS) break
      const res = await supportAPI.upload(file, 'feedback')
      attachments.value.push(res)
    }
  } catch (e) {
    appStore.showToast('error', t('support.feedback.uploadFailed'))
  } finally {
    uploading.value = false
  }
}

function onFileChange(ev: Event) {
  const input = ev.target as HTMLInputElement
  if (!input.files?.length) return
  uploadFiles(Array.from(input.files))
  input.value = ''
}

function removeAttachment(idx: number) {
  attachments.value.splice(idx, 1)
}

// Paste image support
function onPasteImage(ev: ClipboardEvent) {
  const items = ev.clipboardData?.items
  if (!items) return
  const files: File[] = []
  for (const it of items) {
    if (it.type.startsWith('image/')) {
      const f = it.getAsFile()
      if (f) files.push(f)
    }
  }
  if (files.length) {
    ev.preventDefault()
    uploadFiles(files)
  }
}
if (typeof window !== 'undefined') {
  window.addEventListener('paste', onPasteImage)
}
onBeforeUnmount(() => {
  if (typeof window !== 'undefined') window.removeEventListener('paste', onPasteImage)
})

async function submit() {
  if (!canSubmit.value || submitting.value) return
  submitting.value = true
  try {
    await supportAPI.createFeedback({
      type: form.type,
      title: form.title.trim(),
      content: form.content.trim(),
      attachments: attachments.value.map((a) => a.url),
      contact_email: isAuthenticated.value ? undefined : form.contact_email.trim(),
      meta: {
        url: window.location.href,
        ua: navigator.userAgent,
        viewport: `${window.innerWidth}x${window.innerHeight}`,
        locale: locale.value,
        app_version: import.meta.env.VITE_APP_VERSION ?? 'dev'
      }
    })
    appStore.showToast('success', t('support.feedback.submitSuccess'))
    // reset
    form.title = ''
    form.content = ''
    attachments.value = []
    if (isAuthenticated.value) await supportStore.refreshMyFeedback()
    emit('submitted')
  } catch (e: any) {
    appStore.showToast('error', e?.response?.data?.error?.message ?? t('support.feedback.submitFailed'))
  } finally {
    submitting.value = false
  }
}
</script>
