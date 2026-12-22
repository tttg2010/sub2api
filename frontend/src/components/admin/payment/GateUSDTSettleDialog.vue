<template>
  <BaseDialog :show="order !== null" :title="t('payment.gateUsdtOrders.settle.title')" width="normal" @close="close">
    <div v-if="order" class="space-y-4">
      <p class="text-sm leading-6 text-gray-600 dark:text-gray-300">{{ t('payment.gateUsdtOrders.settle.intro') }}</p>
      <form class="space-y-2" @submit.prevent="check">
        <label for="settle-tx-id" class="input-label">{{ t('payment.gateUsdtOrders.settle.txId') }}</label>
        <div class="flex items-start gap-2">
          <input id="settle-tx-id" v-model.trim="txId" class="input min-w-0 flex-1 font-mono text-xs" type="text" autocomplete="off" spellcheck="false" :disabled="submitting" />
          <button class="btn btn-secondary shrink-0" type="submit" :disabled="!txId || checking || submitting">{{ checking ? t('payment.gateUsdtOrders.settle.checking') : t('payment.gateUsdtOrders.settle.check') }}</button>
        </div>
      </form>

      <p v-if="errorMessage" class="rounded-lg bg-red-50 px-3 py-2 text-sm text-red-700 dark:bg-red-500/10 dark:text-red-300" role="alert">{{ errorMessage }}</p>

      <template v-if="preview">
        <dl class="space-y-2 rounded-lg bg-gray-50 p-3 text-sm dark:bg-dark-700" data-testid="settle-preview">
          <div v-for="row in rows" :key="row.label" class="flex justify-between gap-4">
            <dt class="text-gray-500 dark:text-gray-400">{{ row.label }}</dt>
            <dd class="text-right font-medium tabular-nums text-gray-900 dark:text-white">{{ row.value }}</dd>
          </div>
        </dl>
        <p class="text-sm leading-6 text-amber-700 dark:text-amber-300">{{ t('payment.gateUsdtOrders.settle.ownership') }}</p>
        <div v-if="preview.manual_credit" class="space-y-2 rounded-lg border border-red-200 bg-red-50 p-3 text-sm text-red-700 dark:border-red-500/30 dark:bg-red-500/10 dark:text-red-300">
          <p>{{ t('payment.gateUsdtOrders.settle.manualWarning') }}</p>
          <label class="flex items-start gap-2">
            <input v-model="manualConfirmed" class="mt-1" type="checkbox" />
            <span>{{ t('payment.gateUsdtOrders.settle.manualConfirm') }}</span>
          </label>
        </div>
      </template>
    </div>
    <template #footer>
      <div class="flex justify-end gap-3">
        <button class="btn btn-secondary" type="button" :disabled="submitting" @click="close">{{ t('common.cancel') }}</button>
        <button class="btn btn-primary" type="button" data-testid="settle-confirm" :disabled="!preview || submitting || (preview.manual_credit && !manualConfirmed)" @click="settle">
          {{ submitting ? t('payment.gateUsdtOrders.settle.submitting') : t('payment.gateUsdtOrders.settle.confirm', { amount: preview?.credit_amount ?? '—' }) }}
        </button>
      </div>
    </template>
  </BaseDialog>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import BaseDialog from '@/components/common/BaseDialog.vue'
import { gateUsdtAPI } from '@/api/gateUsdt'
import { extractI18nErrorMessage } from '@/utils/apiError'
import type { GateUSDTOrder, GateUSDTSettlement } from '@/types/payment'

const props = defineProps<{ order: GateUSDTOrder | null }>()
const emit = defineEmits<{ close: []; settled: [] }>()
const { t } = useI18n()

const txId = ref('')
const preview = ref<GateUSDTSettlement | null>(null)
const manualConfirmed = ref(false)
const checking = ref(false)
const submitting = ref(false)
const errorMessage = ref('')
let version = 0

const rows = computed(() => preview.value
  ? [
      { label: t('payment.gateUsdtOrders.settle.user'), value: preview.value.user_id },
      { label: t('payment.gateUsdtOrders.settle.pay'), value: preview.value.pay_amount },
      { label: t('payment.gateUsdtOrders.settle.paid'), value: preview.value.paid_amount },
      { label: t('payment.gateUsdtOrders.settle.credit'), value: preview.value.credit_amount },
      { label: t('payment.gateUsdtOrders.settle.paidAt'), value: new Date(preview.value.paid_at).toLocaleString() },
    ]
  : [])

function clearPreview() {
  version += 1
  preview.value = null
  manualConfirmed.value = false
  checking.value = false
  errorMessage.value = ''
}

// What is confirmed must always be what was checked.
watch(txId, clearPreview, { flush: 'sync' })
watch(() => props.order, (order) => {
  txId.value = order?.review_tx_id ?? ''
  clearPreview()
}, { immediate: true })

function close() {
  if (!submitting.value) emit('close')
}

async function check() {
  if (!props.order || !txId.value) return
  clearPreview()
  const current = version
  checking.value = true
  try {
    const res = await gateUsdtAPI.previewSettlement(props.order.trade_no, txId.value)
    if (current === version) preview.value = res.data
  } catch (err: unknown) {
    if (current === version) errorMessage.value = extractI18nErrorMessage(err, t, 'payment.errors', t('common.error'))
  } finally {
    if (current === version) checking.value = false
  }
}

async function settle() {
  const checked = preview.value
  if (!checked || submitting.value || (checked.manual_credit && !manualConfirmed.value)) return
  submitting.value = true
  errorMessage.value = ''
  try {
    await gateUsdtAPI.settleOrder(checked.trade_no, {
      tx_id: checked.tx_id,
      credit_amount: checked.credit_amount,
      confirm_manual_credit: manualConfirmed.value,
    })
    emit('settled')
  } catch (err: unknown) {
    clearPreview()
    errorMessage.value = extractI18nErrorMessage(err, t, 'payment.errors', t('common.error'))
  } finally {
    submitting.value = false
  }
}
</script>
