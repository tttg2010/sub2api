<template>
  <div class="p-4 sm:p-6 max-w-5xl mx-auto">
    <!-- Top bar -->
    <div class="flex items-center justify-between mb-4">
      <button type="button" class="btn btn-ghost" @click="goBack">
        <Icon name="chevronLeft" size="sm" />
        {{ t('admin.support.feedback.backToList') }}
      </button>
      <div v-if="detail" class="flex items-center gap-2">
        <select
          class="input"
          :value="detail.status"
          @change="onChangeStatus(($event.target as HTMLSelectElement).value as FeedbackStatus)"
        >
          <option value="pending">{{ t('support.feedback.status.pending') }}</option>
          <option value="processing">{{ t('support.feedback.status.processing') }}</option>
          <option value="replied">{{ t('support.feedback.status.replied') }}</option>
          <option value="closed">{{ t('support.feedback.status.closed') }}</option>
        </select>
      </div>
    </div>

    <div v-if="loading" class="p-10 text-center text-slate-400 text-sm">
      <LoadingSpinner size="sm" class="inline-block mr-2" /> {{ t('common.loading') }}
    </div>
    <div v-else-if="error" class="p-10 text-center text-red-600 text-sm">{{ error }}</div>
    <template v-else-if="detail">
      <!-- Ticket header -->
      <div class="rounded-xl border border-slate-200 dark:border-dark-700 bg-white dark:bg-dark-900 p-4 mb-4">
        <div class="flex items-start justify-between gap-3">
          <div class="min-w-0">
            <p class="text-xs text-slate-400 font-mono">#{{ detail.id }}</p>
            <h1 class="text-lg font-semibold text-slate-900 dark:text-white mt-0.5">
              <span class="mr-1">{{ typeIcon(detail.type) }}</span>{{ detail.title }}
            </h1>
            <p class="text-xs text-slate-400 mt-1">
              {{ t('admin.support.feedback.submittedBy', { who: detail.user.display || detail.user.email, when: formatDate(detail.created_at) }) }}
            </p>
          </div>
          <span :class="['badge', statusBadge(detail.status)]">
            {{ t('support.feedback.status.' + detail.status) }}
          </span>
        </div>

        <!-- Description -->
        <div class="mt-4 text-sm text-slate-700 dark:text-dark-100 whitespace-pre-wrap">{{ detail.content }}</div>

        <!-- Attachments -->
        <div v-if="detail.attachments?.length" class="mt-4 grid grid-cols-4 sm:grid-cols-6 gap-2">
          <a
            v-for="url in detail.attachments"
            :key="url"
            :href="url"
            target="_blank"
            rel="noopener"
            class="aspect-square rounded-lg overflow-hidden ring-1 ring-slate-200 dark:ring-dark-700 bg-slate-100 dark:bg-dark-800"
          >
            <img :src="url" class="w-full h-full object-cover" />
          </a>
        </div>

        <!-- Meta -->
        <div v-if="hasMeta" class="mt-4 grid grid-cols-1 sm:grid-cols-2 gap-x-6 gap-y-1 text-xs text-slate-500">
          <div v-if="detail.meta.url" class="flex gap-2 min-w-0"><span class="flex-shrink-0 text-slate-400">URL</span><span class="truncate">{{ detail.meta.url }}</span></div>
          <div v-if="detail.meta.ua" class="flex gap-2 min-w-0"><span class="flex-shrink-0 text-slate-400">UA</span><span class="truncate">{{ detail.meta.ua }}</span></div>
          <div v-if="detail.meta.viewport" class="flex gap-2"><span class="text-slate-400">Viewport</span><span>{{ detail.meta.viewport }}</span></div>
          <div v-if="detail.meta.locale" class="flex gap-2"><span class="text-slate-400">Locale</span><span>{{ detail.meta.locale }}</span></div>
          <div v-if="detail.meta.app_version" class="flex gap-2"><span class="text-slate-400">App</span><span>{{ detail.meta.app_version }}</span></div>
        </div>
      </div>

      <!-- Thread -->
      <div class="rounded-xl border border-slate-200 dark:border-dark-700 bg-white dark:bg-dark-900 p-4 mb-4">
        <h2 class="text-sm font-semibold text-slate-700 dark:text-dark-200 mb-3">
          {{ t('admin.support.feedback.thread') }}
        </h2>
        <div v-if="detail.replies.length === 0" class="text-sm text-slate-400 py-4 text-center">
          {{ t('admin.support.feedback.noRepliesYet') }}
        </div>
        <div v-else class="space-y-3">
          <div
            v-for="r in detail.replies"
            :key="r.id"
            :class="[
              'p-3 rounded-lg',
              r.from === 'staff'
                ? 'bg-primary-50/70 dark:bg-primary-900/15 border border-primary-100 dark:border-primary-900/40'
                : r.from === 'system'
                  ? 'bg-slate-50 dark:bg-dark-800 border border-slate-100 dark:border-dark-700 text-slate-500'
                  : 'bg-amber-50/60 dark:bg-amber-900/10 border border-amber-100 dark:border-amber-900/30'
            ]"
          >
            <div class="flex items-center justify-between mb-1">
              <span class="text-xs font-semibold" :class="r.from === 'staff' ? 'text-primary-700 dark:text-primary-300' : 'text-slate-600 dark:text-dark-300'">
                <template v-if="r.from === 'staff'">{{ r.staff_name || t('support.feedback.staff') }} · {{ t('admin.support.feedback.fromStaff') }}</template>
                <template v-else-if="r.from === 'user'">{{ detail.user.display || detail.user.email }} · {{ t('admin.support.feedback.fromUser') }}</template>
                <template v-else>{{ t('admin.support.feedback.fromSystem') }}</template>
              </span>
              <span class="text-[10px] text-slate-400">{{ formatDate(r.created_at) }}</span>
            </div>
            <div v-if="r.from === 'staff'" class="markdown-content text-sm text-slate-700 dark:text-dark-100" v-html="renderMd(r.content_html, r.content_md)"></div>
            <div v-else class="text-sm whitespace-pre-wrap text-slate-700 dark:text-dark-100">{{ r.content_md }}</div>
          </div>
        </div>
      </div>

      <!-- Reply composer -->
      <div class="rounded-xl border border-slate-200 dark:border-dark-700 bg-white dark:bg-dark-900 p-4">
        <div class="flex items-center justify-between mb-2">
          <h2 class="text-sm font-semibold text-slate-700 dark:text-dark-200">
            {{ t('admin.support.feedback.replyTitle') }}
          </h2>
          <div class="flex gap-1 text-xs">
            <button
              type="button"
              class="px-2 py-1 rounded"
              :class="editorMode === 'write' ? 'bg-primary-500 text-white' : 'text-slate-500 hover:bg-slate-100 dark:hover:bg-dark-800'"
              @click="editorMode = 'write'"
            >
              {{ t('admin.support.feedback.editorWrite') }}
            </button>
            <button
              type="button"
              class="px-2 py-1 rounded"
              :class="editorMode === 'preview' ? 'bg-primary-500 text-white' : 'text-slate-500 hover:bg-slate-100 dark:hover:bg-dark-800'"
              @click="editorMode = 'preview'"
            >
              {{ t('admin.support.feedback.editorPreview') }}
            </button>
          </div>
        </div>
        <textarea
          v-if="editorMode === 'write'"
          v-model="replyMd"
          rows="6"
          class="w-full px-3 py-2 text-sm rounded-lg border border-slate-300 dark:border-dark-700
                 bg-white dark:bg-dark-800 text-slate-900 dark:text-dark-50
                 focus:outline-none focus:ring-2 focus:ring-primary-500/30 focus:border-primary-500 resize-y"
          :placeholder="t('admin.support.feedback.replyPlaceholder')"
        ></textarea>
        <div
          v-else
          class="markdown-content min-h-[8rem] px-3 py-2 text-sm rounded-lg border border-slate-200 dark:border-dark-700 bg-slate-50 dark:bg-dark-800 text-slate-700 dark:text-dark-100"
          v-html="previewHtml"
        ></div>

        <div class="mt-3 flex items-center justify-between flex-wrap gap-2">
          <p class="text-xs text-slate-400">{{ t('admin.support.feedback.markdownHint') }}</p>
          <div class="flex items-center gap-2">
            <label class="flex items-center gap-1.5 text-xs text-slate-500 cursor-pointer select-none">
              <input type="checkbox" v-model="markReplied" class="h-3.5 w-3.5 rounded border-slate-300 text-primary-500 focus:ring-primary-500" />
              {{ t('admin.support.feedback.alsoMarkReplied') }}
            </label>
            <button
              type="button"
              class="btn btn-primary"
              :disabled="!canSend"
              @click="sendReply"
            >
              <span v-if="sending">{{ t('common.submitting') }}</span>
              <span v-else>{{ t('admin.support.feedback.sendReply') }}</span>
            </button>
          </div>
        </div>
      </div>
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { marked } from 'marked'
import DOMPurify from 'dompurify'
import {
  adminSupportAPI,
  type AdminFeedbackDetail
} from '@/api/adminSupport'
import type { FeedbackStatus, FeedbackType } from '@/api/support'
import { useAppStore } from '@/stores/app'
import Icon from '@/components/icons/Icon.vue'
import LoadingSpinner from '@/components/common/LoadingSpinner.vue'

const route = useRoute()
const router = useRouter()
const { t } = useI18n()
const appStore = useAppStore()

const id = computed(() => Number(route.params.id))
const detail = ref<AdminFeedbackDetail | null>(null)
const loading = ref(false)
const error = ref<string | null>(null)

const replyMd = ref('')
const editorMode = ref<'write' | 'preview'>('write')
const markReplied = ref(true)
const sending = ref(false)

const hasMeta = computed(() => detail.value && Object.values(detail.value.meta || {}).some(Boolean))
const canSend = computed(() => replyMd.value.trim().length > 0 && !sending.value)

const previewHtml = computed(() => renderMd(undefined, replyMd.value))

function renderMd(html: string | undefined, md: string | undefined): string {
  if (html && html.trim()) return DOMPurify.sanitize(html)
  if (!md) return ''
  const raw = marked.parse(md, { async: false }) as string
  return DOMPurify.sanitize(raw)
}

async function load() {
  loading.value = true
  error.value = null
  try {
    detail.value = await adminSupportAPI.getFeedback(id.value)
  } catch (e: any) {
    error.value = e?.response?.data?.error?.message ?? e?.message ?? 'Failed to load'
  } finally {
    loading.value = false
  }
}

async function onChangeStatus(status: FeedbackStatus) {
  if (!detail.value || detail.value.status === status) return
  try {
    const updated = await adminSupportAPI.patch(detail.value.id, { status })
    detail.value = updated
    appStore.showToast('success', t('admin.support.feedback.statusUpdated'))
  } catch (e: any) {
    appStore.showToast('error', e?.response?.data?.error?.message ?? t('admin.support.feedback.statusUpdateFailed'))
  }
}

async function sendReply() {
  if (!detail.value || !canSend.value) return
  sending.value = true
  try {
    const resp = await adminSupportAPI.reply(detail.value.id, {
      content_md: replyMd.value.trim(),
      transition_to: markReplied.value ? 'replied' : undefined
    })
    // Append locally so we get instant feedback.
    detail.value = {
      ...detail.value,
      status: resp.status,
      replies: [...detail.value.replies, resp.reply]
    }
    replyMd.value = ''
    editorMode.value = 'write'
    appStore.showToast('success', t('admin.support.feedback.replySent'))
  } catch (e: any) {
    appStore.showToast('error', e?.response?.data?.error?.message ?? t('admin.support.feedback.replyFailed'))
  } finally {
    sending.value = false
  }
}

function typeIcon(type: FeedbackType) {
  return { bug: '🐛', feature: '💡', performance: '⚡', other: '❓' }[type]
}

function statusBadge(status: FeedbackStatus) {
  const map: Record<FeedbackStatus, string> = {
    pending: 'badge-gray',
    processing: 'badge-warning',
    replied: 'badge-primary',
    closed: 'badge-gray'
  }
  return map[status]
}

function formatDate(iso: string) {
  return new Date(iso).toLocaleString()
}

function goBack() {
  router.push({ name: 'AdminSupportFeedback' })
}

onMounted(load)
</script>

<style scoped>
.markdown-content :deep(p) { margin: 0.25rem 0; }
.markdown-content :deep(pre) { background: rgba(15,23,42,.05); padding: .5rem; border-radius: .375rem; overflow-x: auto; }
.markdown-content :deep(code) { font-family: ui-monospace, monospace; font-size: .85em; }
.markdown-content :deep(a) { color: rgb(13 148 136); text-decoration: underline; }
.markdown-content :deep(ul), .markdown-content :deep(ol) { margin: 0.25rem 0; padding-left: 1.25rem; }
.markdown-content :deep(blockquote) { border-left: 3px solid rgba(13,148,136,.5); padding-left: .75rem; color: #64748b; }
</style>
