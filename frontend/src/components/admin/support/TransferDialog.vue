<template>
  <BaseDialog :show="show" :title="t('admin.support.chat.transferDialog.title')" @close="$emit('close')">
    <div class="space-y-3">
      <p class="text-sm text-slate-600 dark:text-dark-300">
        {{ t('admin.support.chat.transferDialog.description') }}
      </p>
      <div v-if="loading" class="text-sm text-slate-400 py-6 text-center">
        <LoadingSpinner size="sm" class="inline-block mr-2" />{{ t('common.loading') }}
      </div>
      <div v-else-if="options.length === 0" class="text-sm text-slate-400 py-6 text-center">
        {{ t('admin.support.chat.transferDialog.noStaff') }}
      </div>
      <div v-else class="space-y-1 max-h-64 overflow-y-auto">
        <label
          v-for="o in options"
          :key="o.id"
          class="flex items-center gap-2 px-3 py-2 rounded-lg border cursor-pointer transition"
          :class="selectedId === o.id
            ? 'border-primary-500 bg-primary-50 dark:bg-primary-900/20'
            : 'border-slate-200 dark:border-dark-700 hover:border-primary-400'"
        >
          <input type="radio" :value="o.id" v-model="selectedId" class="h-4 w-4 text-primary-500 focus:ring-primary-500" />
          <div class="min-w-0">
            <p class="text-sm font-medium text-slate-800 dark:text-dark-100 truncate">
              {{ o.display || o.username || o.email }}
            </p>
            <p class="text-xs text-slate-400 truncate">{{ o.email }}</p>
          </div>
        </label>
      </div>
    </div>
    <template #footer>
      <button type="button" class="btn btn-ghost" @click="$emit('close')">
        {{ t('common.cancel') }}
      </button>
      <button
        type="button"
        class="btn btn-primary"
        :disabled="!selectedId || submitting"
        @click="submit"
      >
        <span v-if="submitting">{{ t('common.submitting') }}</span>
        <span v-else>{{ t('admin.support.chat.transferDialog.confirm') }}</span>
      </button>
    </template>
  </BaseDialog>
</template>

<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { staffSupportAPI, type StaffUser } from '@/api/staffSupport'
import BaseDialog from '@/components/common/BaseDialog.vue'
import LoadingSpinner from '@/components/common/LoadingSpinner.vue'

const props = defineProps<{ show: boolean; sessionId: string | null }>()
const emit = defineEmits<{
  (e: 'close'): void
  (e: 'submit', toStaffId: number): void
}>()

const { t } = useI18n()
const options = ref<StaffUser[]>([])
const loading = ref(false)
const selectedId = ref<number | null>(null)
const submitting = ref(false)

async function load() {
  loading.value = true
  try {
    options.value = await staffSupportAPI.listStaff()
  } catch {
    options.value = []
  } finally {
    loading.value = false
  }
}

watch(
  () => props.show,
  (v) => {
    if (v) {
      selectedId.value = null
      load()
    }
  }
)

function submit() {
  if (!selectedId.value) return
  submitting.value = true
  emit('submit', selectedId.value)
  // Parent clears submitting state by closing the dialog.
  submitting.value = false
}
</script>
