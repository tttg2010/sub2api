<template>
  <section class="space-y-4" data-testid="gate-usdt-panel">
    <div class="card overflow-hidden border border-gray-200 bg-white dark:border-dark-700 dark:bg-dark-900">
      <div class="border-b border-gray-100 bg-white px-5 py-4 dark:border-dark-700 dark:bg-dark-900 sm:px-6">
        <div class="flex flex-wrap items-start justify-between gap-3">
          <div>
            <div class="flex items-center gap-2">
              <span class="rounded-md bg-emerald-50 px-2 py-1 text-xs font-semibold text-emerald-700 dark:bg-emerald-500/10 dark:text-emerald-300">USDT</span>
              <h2 class="text-base font-semibold text-gray-900 dark:text-white">{{ t('payment.gateUsdt.title') }}</h2>
            </div>
            <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">{{ t('payment.gateUsdt.subtitle') }}</p>
          </div>
          <span class="shrink-0 whitespace-nowrap rounded-full border border-gray-200 px-2.5 py-1 text-xs font-medium text-gray-600 dark:border-dark-600 dark:text-gray-300">{{ t('payment.gateUsdt.network') }}</span>
        </div>
      </div>

      <div v-if="loadingOrder" class="flex items-center justify-center px-6 py-12">
        <span class="h-7 w-7 animate-spin rounded-full border-2 border-emerald-500 border-t-transparent"></span>
      </div>

      <div v-else class="space-y-5 p-5 sm:p-6">
        <div v-if="errorMessage" class="rounded-lg border border-red-200 bg-red-50 px-4 py-3 text-sm text-red-700 dark:border-red-500/30 dark:bg-red-500/10 dark:text-red-300" role="alert">
          {{ errorMessage }}
        </div>

        <template v-if="activeOrder && activeOrder.status === 'PENDING' && !isExpired(activeOrder)">
          <div class="rounded-xl border border-emerald-200 bg-emerald-50/70 p-4 dark:border-emerald-500/30 dark:bg-emerald-500/10">
            <div class="flex flex-wrap items-start justify-between gap-3">
              <div>
                <p class="text-xs font-medium text-emerald-700 dark:text-emerald-300">{{ t('payment.gateUsdt.pendingTitle') }}</p>
                <p class="mt-1 text-2xl font-bold tabular-nums text-gray-900 dark:text-white">{{ remainingDisplay }}</p>
              </div>
              <span class="shrink-0 whitespace-nowrap rounded-full bg-emerald-100 px-2.5 py-1 text-xs font-medium text-emerald-700 dark:bg-emerald-400/20 dark:text-emerald-200">{{ t('payment.gateUsdt.status.pending') }}</span>
            </div>
          </div>

          <div v-if="showInstructions" class="grid gap-4 sm:grid-cols-2">
            <div class="rounded-xl border border-gray-200 bg-gray-50 p-4 dark:border-dark-600 dark:bg-dark-800">
              <p class="text-xs text-gray-500 dark:text-gray-400">{{ t('payment.gateUsdt.payAmount') }}</p>
              <div class="mt-2 flex items-center justify-between gap-3">
                <p class="break-all font-mono text-lg font-semibold tabular-nums text-gray-900 dark:text-white">{{ activeOrder.pay_amount }} USDT</p>
                <button class="btn btn-secondary shrink-0 whitespace-nowrap border border-gray-300 bg-white px-2.5 py-1.5 text-xs text-gray-700 dark:border-dark-500 dark:bg-dark-700 dark:text-gray-100 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary-500" type="button" :disabled="!exactPayAmount" @click="copyValue(activeOrder.pay_amount, 'pay')">{{ copiedKey === 'pay' ? t('common.copied') : t('common.copy') }}</button>
              </div>
              <p class="mt-2 text-xs leading-5 text-gray-500 dark:text-gray-400">{{ t('payment.gateUsdt.payAmountHint', { amount: activeOrder.amount }) }}</p>
            </div>
            <div class="rounded-xl border border-gray-200 bg-gray-50 p-4 dark:border-dark-600 dark:bg-dark-800">
              <p class="text-xs text-gray-500 dark:text-gray-400">{{ t('payment.gateUsdt.address') }}</p>
              <div class="mt-2 flex items-start justify-between gap-3">
                <p class="break-all font-mono text-sm leading-6 text-gray-900 dark:text-white">{{ activeOrder.address || '—' }}</p>
                <button v-if="activeOrder.address" class="btn btn-secondary shrink-0 whitespace-nowrap border border-gray-300 bg-white px-2.5 py-1.5 text-xs text-gray-700 dark:border-dark-500 dark:bg-dark-700 dark:text-gray-100 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary-500" type="button" @click="copyValue(activeOrder.address, 'address')">{{ copiedKey === 'address' ? t('common.copied') : t('common.copy') }}</button>
              </div>
            </div>
          </div>

          <div v-if="showInstructions" class="flex flex-col items-center gap-3 rounded-xl border border-gray-200 p-4 dark:border-dark-600 sm:flex-row sm:items-start">
            <div v-if="!qrFailed" class="shrink-0 rounded-lg border border-gray-200 bg-white p-2 dark:border-dark-500">
              <canvas ref="qrCanvas" :aria-label="t('payment.gateUsdt.address')"></canvas>
            </div>
            <div class="space-y-1 text-sm leading-6 text-gray-600 dark:text-gray-300">
              <p class="font-medium text-gray-900 dark:text-white">{{ t('payment.gateUsdt.instructionsTitle') }}</p>
              <p>{{ t('payment.gateUsdt.instructionsNetwork') }}</p>
              <p>{{ t('payment.gateUsdt.instructionsFee') }}</p>
              <p class="font-medium text-amber-700 dark:text-amber-300">{{ t('payment.gateUsdt.instructionsExact') }}</p>
              <p>{{ t('payment.gateUsdt.instructionsServer') }}</p>
              <p>{{ t('payment.gateUsdt.beforePay') }}</p>
            </div>
          </div>

          <div v-if="showInstructions && canOpenImToken" class="space-y-2" data-testid="imtoken-entry">
            <a class="btn btn-primary w-full py-3 text-base" :href="IMTOKEN_ASSETS_LINK">{{ t('payment.gateUsdt.imTokenOpen') }}</a>
            <p class="text-xs leading-5 text-gray-500 dark:text-gray-400">{{ t('payment.gateUsdt.imTokenHint') }}</p>
          </div>

          <div v-if="!showInstructions" class="rounded-xl border border-amber-200 bg-amber-50 p-4 text-sm leading-6 text-amber-800 dark:border-amber-500/30 dark:bg-amber-500/10 dark:text-amber-200">
            <p class="font-medium">{{ t('payment.gateUsdt.addressPendingTitle') }}</p>
            <p class="mt-1">{{ t('payment.gateUsdt.addressPendingDescription') }}</p>
            <button class="btn btn-secondary mt-3 px-3 py-1.5 text-xs" type="button" @click="refreshOrder">{{ t('common.refresh') }}</button>
          </div>

          <div class="flex flex-wrap items-center justify-between gap-2 text-xs text-gray-500 dark:text-gray-400">
            <span class="min-w-0 break-words">{{ t('payment.gateUsdt.tradeNo') }}: <span class="break-all font-mono text-gray-700 dark:text-gray-300">{{ activeOrder.trade_no }}</span></span>
          </div>
        </template>

        <template v-else-if="activeOrder && activeOrder.status === 'COMPLETED'">
          <div class="rounded-xl border border-emerald-200 bg-emerald-50 p-5 text-center dark:border-emerald-500/30 dark:bg-emerald-500/10">
            <div class="mx-auto flex h-12 w-12 items-center justify-center rounded-full bg-emerald-100 text-emerald-600 dark:bg-emerald-400/20 dark:text-emerald-300">✓</div>
            <p class="mt-3 text-lg font-semibold text-gray-900 dark:text-white">{{ t('payment.gateUsdt.completedTitle') }}</p>
            <p class="mt-1 text-sm text-gray-600 dark:text-gray-300">{{ t('payment.gateUsdt.completedAmount', { amount: Number(activeOrder.credited_amount ?? activeOrder.amount) }) }}</p>
            <dl class="mx-auto mt-3 grid max-w-md grid-cols-1 gap-2 text-left text-xs sm:grid-cols-2">
              <div><dt class="text-gray-500 dark:text-gray-400">{{ t('payment.gateUsdtOrders.paidAt') }}</dt><dd class="mt-0.5 text-gray-800 dark:text-gray-200">{{ activeOrder.paid_at ? new Date(activeOrder.paid_at).toLocaleString() : '—' }}</dd></div>
              <div><dt class="text-gray-500 dark:text-gray-400">{{ t('payment.gateUsdtOrders.txId') }}</dt><dd class="mt-0.5 break-all font-mono text-gray-800 dark:text-gray-200">{{ activeOrder.tx_id || '—' }}</dd></div>
            </dl>
            <button class="btn btn-primary mt-4" type="button" @click="resetForNewOrder">{{ t('payment.gateUsdt.createAnother') }}</button>
          </div>
        </template>

        <template v-else-if="activeOrder && activeOrder.status === 'REVIEW'">
          <div class="rounded-xl border border-amber-200 bg-amber-50 p-5 dark:border-amber-500/30 dark:bg-amber-500/10">
            <p class="text-base font-semibold text-gray-900 dark:text-white">{{ t('payment.gateUsdt.reviewTitle') }}</p>
            <p class="mt-1 text-sm leading-6 text-gray-600 dark:text-gray-300">{{ t('payment.gateUsdt.reviewDescription') }}</p>
            <p v-if="activeOrder.review_reason" class="mt-3 rounded-lg bg-white/70 px-3 py-2 text-sm text-gray-700 dark:bg-dark-800/60 dark:text-gray-200">{{ activeOrder.review_reason }}</p>
            <p v-if="activeOrder.review_tx_id" class="mt-3 break-all font-mono text-xs text-gray-500 dark:text-gray-400">{{ t('payment.gateUsdt.reviewTx') }}: {{ activeOrder.review_tx_id }}</p>
          </div>
        </template>

        <template v-else-if="activeOrder && activeOrder.status === 'EXPIRED'">
          <div class="rounded-xl border border-gray-200 bg-gray-50 p-5 text-center dark:border-dark-600 dark:bg-dark-800">
            <p class="text-base font-semibold text-gray-900 dark:text-white">{{ t('payment.gateUsdt.expiredTitle') }}</p>
            <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">{{ t('payment.gateUsdt.expiredDescription') }}</p>
            <button class="btn btn-primary mt-4" type="button" @click="resetForNewOrder">{{ t('payment.gateUsdt.createNew') }}</button>
          </div>
        </template>

        <template v-else>
          <div class="space-y-4">
            <div>
              <label for="gate-usdt-amount" class="input-label">{{ t('payment.gateUsdt.amountLabel') }}</label>
              <div class="mt-1 flex items-center rounded-lg border border-gray-200 bg-white shadow-sm dark:border-dark-600 dark:bg-dark-800">
                <span class="pl-3 text-sm font-medium text-gray-500 dark:text-gray-400">USD</span>
                <input id="gate-usdt-amount" :value="amountInput" class="w-full bg-transparent px-3 py-3 text-right text-lg font-semibold tabular-nums text-gray-900 outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-primary-500 dark:text-white" type="text" inputmode="decimal" autocomplete="off" :placeholder="String(minAmount || 1)" @input="sanitizeAmount" />
              </div>
              <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">{{ amountHint }}</p>
              <p v-if="amountError" class="mt-1 text-xs text-red-600 dark:text-red-300" role="alert">{{ amountError }}</p>
            </div>
            <div class="rounded-lg border border-gray-200 bg-gray-50 px-4 py-3 text-sm text-gray-600 dark:border-dark-600 dark:bg-dark-800 dark:text-gray-300">
              <p>{{ t('payment.gateUsdt.rate') }}</p>
              <p class="mt-1">{{ t('payment.gateUsdt.tail') }}</p>
              <p class="mt-1">{{ t('payment.gateUsdt.validity') }}</p>
            </div>
            <button class="btn btn-primary w-full py-3 text-base" type="button" :disabled="!canSubmit || creating" @click="createOrder">
              <span v-if="creating" class="flex items-center justify-center gap-2"><span class="h-4 w-4 animate-spin rounded-full border-2 border-white border-t-transparent"></span>{{ t('common.processing') }}</span>
              <span v-else>{{ t('payment.gateUsdt.createOrder') }}</span>
            </button>
          </div>
        </template>
      </div>
    </div>

    <p v-if="!activeOrder || activeOrder.status === 'EXPIRED'" class="px-1 text-xs leading-5 text-gray-500 dark:text-gray-400">{{ t('payment.gateUsdt.footerHint') }}</p>
  </section>
</template>

<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import QRCode from 'qrcode'
import { gateUsdtAPI } from '@/api/gateUsdt'
import { extractI18nErrorMessage } from '@/utils/apiError'
import { IMTOKEN_ASSETS_LINK, isMobileBrowser } from '@/utils/imToken'
import type { GateUSDTOrder } from '@/types/payment'

const props = withDefaults(defineProps<{
  enabled?: boolean
  minAmount?: number
  maxAmount?: number
}>(), {
  enabled: false,
  minAmount: 1,
  maxAmount: 0,
})

const emit = defineEmits<{ completed: [order: GateUSDTOrder] }>()
const { t } = useI18n()

const amountInput = ref('')
const activeOrder = ref<GateUSDTOrder | null>(null)
const loadingOrder = ref(true)
const creating = ref(false)
const errorMessage = ref('')
const copiedKey = ref<'pay' | 'address' | ''>('')
const remainingSeconds = ref(0)
const qrCanvas = ref<HTMLCanvasElement | null>(null)
const qrFailed = ref(false)
const canOpenImToken = isMobileBrowser()

let countdownTimer: number | null = null
let pollTimer: number | null = null
let copyTimer: number | null = null
let pollInFlight = false
let requestVersion = 0
let componentMounted = false

const minAmount = computed(() => Number.isInteger(props.minAmount) && props.minAmount > 0 ? props.minAmount : 1)
const maxAmount = computed(() => Number.isInteger(props.maxAmount) && props.maxAmount >= minAmount.value ? props.maxAmount : 0)
const amountHint = computed(() => {
  if (maxAmount.value > 0) return t('payment.gateUsdt.amountHintRange', { min: minAmount.value, max: maxAmount.value })
  return t('payment.gateUsdt.amountHintMin', { min: minAmount.value })
})
const amount = computed<number | null>(() => {
  const raw = amountInput.value.trim()
  if (!/^\d+$/.test(raw)) return null
  const parsed = Number(raw)
  return Number.isSafeInteger(parsed) ? parsed : null
})
const amountError = computed(() => {
  const raw = amountInput.value.trim()
  if (!raw) return ''
  if (!/^\d+$/.test(raw) || amount.value == null) return t('payment.gateUsdt.amountInvalidInteger')
  if (amount.value < minAmount.value) return t('payment.gateUsdt.amountInvalid', { min: minAmount.value })
  if (maxAmount.value > 0 && amount.value > maxAmount.value) return t('payment.gateUsdt.amountInvalidMax', { max: maxAmount.value })
  return ''
})
const canSubmit = computed(() => props.enabled && amount.value != null && amount.value > 0 && Number.isInteger(amount.value) && !amountError.value)
const exactPayAmount = computed(() => !!activeOrder.value && /^\d+\.\d{6}$/.test(activeOrder.value.pay_amount))
const showInstructions = computed(() => {
  const order = activeOrder.value
  return props.enabled && order?.status === 'PENDING' && order.network === 'TRON/TRC20'
    && !!order.address && exactPayAmount.value && remainingSeconds.value > 0
})
const remainingDisplay = computed(() => {
  const minutes = Math.floor(remainingSeconds.value / 60)
  const seconds = remainingSeconds.value % 60
  return `${String(minutes).padStart(2, '0')}:${String(seconds).padStart(2, '0')}`
})

function isExpired(order: GateUSDTOrder): boolean {
  const expiry = Date.parse(order.expires_at)
  return !Number.isFinite(expiry) || expiry <= Date.now()
}

function clearTimers() {
  if (countdownTimer) window.clearInterval(countdownTimer)
  if (pollTimer) window.clearInterval(pollTimer)
  if (copyTimer) window.clearTimeout(copyTimer)
  copiedKey.value = ''
  countdownTimer = null
  pollTimer = null
  copyTimer = null
}

function updateCountdown() {
  if (!activeOrder.value || activeOrder.value.status !== 'PENDING') {
    remainingSeconds.value = 0
    return
  }
  const seconds = Math.max(0, Math.ceil((new Date(activeOrder.value.expires_at).getTime() - Date.now()) / 1000))
  remainingSeconds.value = seconds
  if (seconds <= 0) {
    clearTimers()
    activeOrder.value = { ...activeOrder.value, status: 'EXPIRED' }
  }
}

function startTimers() {
  clearTimers()
  if (!componentMounted || !activeOrder.value || activeOrder.value.status !== 'PENDING' || isExpired(activeOrder.value)) {
    updateCountdown()
    return
  }
  updateCountdown()
  countdownTimer = window.setInterval(updateCountdown, 1000)
  pollTimer = window.setInterval(() => { void refreshOrder() }, 5000)
}

async function renderQr() {
  await nextTick()
  const order = activeOrder.value
  if (!qrCanvas.value || !order?.address || !showInstructions.value || isExpired(order)) return
  try {
    await QRCode.toCanvas(qrCanvas.value, order.address, { width: 180, margin: 4, errorCorrectionLevel: 'M' })
  } catch {
    // Never keep a blank or stale QR on screen. The verified text can still be copied.
    qrFailed.value = true
  }
}

function sanitizeAmount(event: Event) {
  const target = event.target as HTMLInputElement | null
  amountInput.value = target?.value ?? ''
}

async function copyValue(value: string | undefined, key: 'pay' | 'address') {
  if (!value || !showInstructions.value || !activeOrder.value || isExpired(activeOrder.value)) return
  if (key === 'pay' && !/^\d+\.\d{6}$/.test(value)) {
    errorMessage.value = t('payment.gateUsdt.copyExactAmountOnly')
    return
  }
  if (!navigator.clipboard?.writeText) {
    errorMessage.value = t('payment.gateUsdt.copyUnsupported')
    return
  }
  try {
    await navigator.clipboard.writeText(value)
    if (!componentMounted) return
    copiedKey.value = key
    if (copyTimer) window.clearTimeout(copyTimer)
    copyTimer = window.setTimeout(() => {
      if (copiedKey.value === key) copiedKey.value = ''
      copyTimer = null
    }, 1600)
  } catch {
    errorMessage.value = t('payment.gateUsdt.copyFailed')
  }
}

function normalizeOrder(data: GateUSDTOrder): GateUSDTOrder {
  return { ...data, pay_amount: String(data.pay_amount || '') }
}

function setOrder(order: GateUSDTOrder | null) {
  activeOrder.value = order ? normalizeOrder(order) : null
  if (activeOrder.value?.status === 'PENDING' && isExpired(activeOrder.value)) {
    activeOrder.value = { ...activeOrder.value, status: 'EXPIRED' }
  }
  startTimers()
  if (activeOrder.value?.status === 'COMPLETED') emit('completed', activeOrder.value)
}

async function loadPendingOrder() {
  const version = ++requestVersion
  loadingOrder.value = true
  errorMessage.value = ''
  try {
    const response = await gateUsdtAPI.getMyOrders({ page: 1, page_size: 20, status: 'PENDING' })
    if (version !== requestVersion) return
    const pending = (response.data.items || []).find(order => order.status === 'PENDING' && !isExpired(order))
    if (!pending) {
      setOrder(null)
      return
    }
    const detail = await gateUsdtAPI.getOrder(pending.trade_no)
    if (version !== requestVersion) return
    setOrder(detail.data)
  } catch (err: unknown) {
    if (version === requestVersion) errorMessage.value = extractI18nErrorMessage(err, t, 'payment.errors', t('common.error'))
  } finally {
    if (version === requestVersion) loadingOrder.value = false
  }
}

async function refreshOrder() {
  const order = activeOrder.value
  if (!order?.trade_no || order.status !== 'PENDING' || pollInFlight) return
  const version = requestVersion
  pollInFlight = true
  try {
    const response = await gateUsdtAPI.getOrder(order.trade_no)
    if (!componentMounted || version !== requestVersion || activeOrder.value?.trade_no !== order.trade_no) return
    const next = response.data
    if (next.trade_no !== order.trade_no) return
    errorMessage.value = ''
    setOrder(next)
  } catch (err: unknown) {
    // Keep the payment prompt visible during transient polling failures. A manual refresh can retry.
    if (componentMounted && version === requestVersion && activeOrder.value?.trade_no === order.trade_no && errorMessage.value === '') {
      errorMessage.value = extractI18nErrorMessage(err, t, 'payment.errors', t('common.error'))
    }
  } finally {
    pollInFlight = false
  }
}

async function createOrder() {
  if (!canSubmit.value || creating.value) return
  creating.value = true
  errorMessage.value = ''
  const version = ++requestVersion
  try {
    const response = await gateUsdtAPI.createOrder(amount.value as number)
    if (!componentMounted || version !== requestVersion) return
    setOrder(response.data)
  } catch (err: unknown) {
    if (!componentMounted || version !== requestVersion) return
    const reason = typeof err === 'object' && err && 'reason' in err ? String((err as { reason?: unknown }).reason || '') : ''
    if (reason === 'GATE_USDT_PENDING') {
      await loadPendingOrder()
      if (componentMounted) errorMessage.value = t('payment.gateUsdt.pendingConflict')
    } else if (reason === 'GATE_USDT_DISABLED') {
      errorMessage.value = t('payment.gateUsdt.errors.disabled')
    } else if (reason === 'GATE_USDT_UNAVAILABLE') {
      errorMessage.value = t('payment.gateUsdt.errors.unavailable')
    } else if (reason === 'GATE_USDT_LIMIT') {
      errorMessage.value = t('payment.gateUsdt.errors.limit')
    } else if (reason === 'INVALID_AMOUNT') {
      errorMessage.value = t('payment.gateUsdt.errors.invalidAmount')
    } else {
      errorMessage.value = extractI18nErrorMessage(err, t, 'payment.errors', t('common.error'))
    }
  } finally {
    if (componentMounted) creating.value = false
  }
}

function resetForNewOrder() {
  requestVersion += 1
  clearTimers()
  activeOrder.value = null
  amountInput.value = ''
  errorMessage.value = ''
  copiedKey.value = ''
}

// A recovered order can arrive while the loading branch is still mounted.
watch([qrCanvas, () => activeOrder.value?.address], ([canvas]) => {
  if (canvas && componentMounted) void renderQr()
}, { flush: 'post' })
watch(() => activeOrder.value?.trade_no, () => { qrFailed.value = false })
onMounted(() => { componentMounted = true; void loadPendingOrder() })
onUnmounted(() => {
  componentMounted = false
  requestVersion += 1
  clearTimers()
})
</script>
