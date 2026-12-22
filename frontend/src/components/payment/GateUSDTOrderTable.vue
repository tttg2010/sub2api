<template>
  <div>
    <div v-if="loading" class="space-y-3" data-testid="gate-usdt-orders-loading">
      <div v-for="i in 3" :key="i" class="h-20 animate-pulse rounded-lg bg-gray-100 dark:bg-dark-800"></div>
    </div>
    <div v-else-if="orders.length === 0" class="rounded-lg border border-gray-200 bg-white px-4 py-12 text-center text-sm text-gray-500 dark:border-dark-700 dark:bg-dark-900 dark:text-gray-400">
      {{ t('payment.gateUsdtOrders.empty') }}
    </div>
    <div v-else class="hidden overflow-x-auto rounded-lg border border-gray-200 dark:border-dark-700 md:block">
      <table class="w-full min-w-[760px] divide-y divide-gray-200 dark:divide-dark-700">
        <thead class="bg-gray-50 dark:bg-dark-800">
          <tr>
            <th v-for="column in columns" :key="column.key" class="whitespace-nowrap px-3 py-3 text-left text-xs font-medium uppercase tracking-wide text-gray-500 dark:text-gray-400">{{ column.label }}</th>
          </tr>
        </thead>
        <tbody class="divide-y divide-gray-200 bg-white dark:divide-dark-700 dark:bg-dark-900">
          <tr v-for="order in orders" :key="order.trade_no" class="align-top">
            <td class="min-w-[10rem] max-w-56 px-3 py-3 break-all font-mono text-xs text-gray-800 dark:text-gray-200">{{ order.trade_no }}</td>
            <td v-if="showUser" class="px-3 py-3 text-sm tabular-nums text-gray-700 dark:text-gray-300">{{ order.user_id ?? '—' }}</td>
            <td class="px-3 py-3 text-sm tabular-nums text-gray-900 dark:text-white">{{ order.amount }} USD<p v-if="creditDiffers(order)" class="mt-1 text-xs text-gray-500 dark:text-gray-400">{{ t('payment.gateUsdtOrders.credited') }}: {{ order.credited_amount }}</p></td>
            <td class="px-3 py-3 font-mono text-sm tabular-nums text-gray-900 dark:text-white">{{ order.pay_amount }}<span class="ml-1 text-xs text-gray-500">USDT</span></td>
            <td class="px-3 py-3 text-sm text-gray-700 dark:text-gray-300">{{ order.paid_amount || '—' }}</td>
            <td class="px-3 py-3 text-sm text-gray-700 dark:text-gray-300">{{ order.network }}</td>
            <td class="px-3 py-3"><span :class="statusClass(order.status)" class="inline-flex shrink-0 whitespace-nowrap rounded-full px-2 py-1 text-xs font-medium">{{ statusLabel(order.status) }}</span></td>
            <td class="px-3 py-3 text-xs text-gray-500 dark:text-gray-400">{{ formatDate(order.created_at) }}</td>
            <td class="px-3 py-3 text-xs text-gray-500 dark:text-gray-400">{{ order.paid_at ? formatDate(order.paid_at) : '—' }}</td>
            <td class="min-w-[14rem] max-w-72 px-3 py-3 break-all font-mono text-xs text-gray-600 dark:text-gray-300">{{ order.tx_id || '—' }}</td>
            <td v-if="showUser" class="max-w-64 px-3 py-3 text-xs text-gray-600 dark:text-gray-300">
              <p v-if="order.review_reason">{{ order.review_reason }}</p>
              <p v-if="order.review_tx_id" class="mt-1 break-all font-mono text-gray-500 dark:text-gray-400">{{ t('payment.gateUsdtOrders.reviewTx') }}: {{ order.review_tx_id }}</p>
              <button v-if="order.status !== 'COMPLETED'" class="btn btn-secondary mt-2 whitespace-nowrap px-2.5 py-1.5 text-xs" type="button" @click="emit('settle', order)">{{ t('payment.gateUsdtOrders.settle.action') }}</button>
              <span v-else>—</span>
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <div v-if="!loading" class="mt-3 space-y-3 md:hidden">
      <div v-for="order in orders" :key="`mobile-${order.trade_no}`" class="rounded-lg border border-gray-200 bg-white p-4 dark:border-dark-700 dark:bg-dark-900">
        <div class="flex min-w-0 items-start justify-between gap-3">
          <div class="min-w-0">
            <p class="break-all font-mono text-xs text-gray-500 dark:text-gray-400">{{ order.trade_no }}</p>
            <p class="mt-1 text-sm font-semibold text-gray-900 dark:text-white">{{ order.amount }} USD</p>
            <p v-if="creditDiffers(order)" class="mt-0.5 text-xs text-gray-500 dark:text-gray-400">{{ t('payment.gateUsdtOrders.credited') }}: {{ order.credited_amount }}</p>
          </div>
          <span :class="statusClass(order.status)" class="inline-flex shrink-0 whitespace-nowrap rounded-full px-2 py-1 text-xs font-medium">{{ statusLabel(order.status) }}</span>
        </div>
        <dl class="mt-3 grid grid-cols-2 gap-x-4 gap-y-2 text-xs">
          <div><dt class="text-gray-500 dark:text-gray-400">{{ t('payment.gateUsdtOrders.payAmount') }}</dt><dd class="mt-0.5 font-mono text-gray-800 dark:text-gray-200">{{ order.pay_amount }} USDT</dd></div>
          <div><dt class="text-gray-500 dark:text-gray-400">{{ t('payment.gateUsdtOrders.paidAmount') }}</dt><dd class="mt-0.5 text-gray-800 dark:text-gray-200">{{ order.paid_amount || '—' }}</dd></div>
          <div><dt class="text-gray-500 dark:text-gray-400">{{ t('payment.gateUsdtOrders.network') }}</dt><dd class="mt-0.5 text-gray-800 dark:text-gray-200">{{ order.network }}</dd></div>
          <div><dt class="text-gray-500 dark:text-gray-400">{{ t('payment.gateUsdtOrders.createdAt') }}</dt><dd class="mt-0.5 text-gray-800 dark:text-gray-200">{{ formatDate(order.created_at) }}</dd></div>
          <div><dt class="text-gray-500 dark:text-gray-400">{{ t('payment.gateUsdtOrders.paidAt') }}</dt><dd class="mt-0.5 text-gray-800 dark:text-gray-200">{{ order.paid_at ? formatDate(order.paid_at) : '—' }}</dd></div>
          <div class="col-span-2"><dt class="text-gray-500 dark:text-gray-400">{{ t('payment.gateUsdtOrders.txId') }}</dt><dd class="mt-0.5 break-all font-mono text-gray-800 dark:text-gray-200">{{ order.tx_id || '—' }}</dd></div>
          <div v-if="showUser"><dt class="text-gray-500 dark:text-gray-400">{{ t('payment.gateUsdtOrders.userId') }}</dt><dd class="mt-0.5 text-gray-800 dark:text-gray-200">{{ order.user_id ?? '—' }}</dd></div>
          <div v-if="showUser" class="col-span-2"><dt class="text-gray-500 dark:text-gray-400">{{ t('payment.gateUsdtOrders.review') }}</dt><dd class="mt-0.5 break-words text-gray-800 dark:text-gray-200">{{ order.review_reason || '—' }}<span v-if="order.review_tx_id" class="mt-1 block break-all font-mono text-gray-500">{{ order.review_tx_id }}</span></dd></div>
        </dl>
        <button v-if="showUser && order.status !== 'COMPLETED'" class="btn btn-secondary mt-3 w-full text-sm" type="button" @click="emit('settle', order)">{{ t('payment.gateUsdtOrders.settle.action') }}</button>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { GateUSDTOrder, GateUSDTOrderStatus } from '@/types/payment'

const props = withDefaults(defineProps<{
  orders: GateUSDTOrder[]
  loading: boolean
  showUser?: boolean
}>(), { showUser: false })

const emit = defineEmits<{ settle: [order: GateUSDTOrder] }>()
const { t } = useI18n()
const columns = computed(() => {
  const result = [
    { key: 'trade_no', label: t('payment.gateUsdtOrders.tradeNo') },
  ]
  if (props.showUser) result.push({ key: 'user_id', label: t('payment.gateUsdtOrders.userId') })
  result.push(
    { key: 'amount', label: t('payment.gateUsdtOrders.amount') },
    { key: 'pay_amount', label: t('payment.gateUsdtOrders.payAmount') },
    { key: 'paid_amount', label: t('payment.gateUsdtOrders.paidAmount') },
    { key: 'network', label: t('payment.gateUsdtOrders.network') },
    { key: 'status', label: t('payment.gateUsdtOrders.status') },
    { key: 'created_at', label: t('payment.gateUsdtOrders.createdAt') },
    { key: 'paid_at', label: t('payment.gateUsdtOrders.paidAt') },
    { key: 'tx_id', label: t('payment.gateUsdtOrders.txId') },
  )
  if (props.showUser) result.push({ key: 'review', label: t('payment.gateUsdtOrders.review') })
  return result
})

function creditDiffers(order: GateUSDTOrder): boolean {
  return order.credited_amount != null && Number(order.credited_amount) !== order.amount
}

function formatDate(value: string): string {
  const parsed = new Date(value)
  return Number.isNaN(parsed.getTime()) ? value : parsed.toLocaleString()
}

function statusLabel(status: GateUSDTOrderStatus): string {
  return t(`payment.gateUsdtOrders.statuses.${status.toLowerCase()}`)
}

function statusClass(status: GateUSDTOrderStatus): string {
  if (status === 'COMPLETED') return 'bg-emerald-100 text-emerald-700 dark:bg-emerald-400/20 dark:text-emerald-200'
  if (status === 'REVIEW') return 'bg-amber-100 text-amber-700 dark:bg-amber-400/20 dark:text-amber-200'
  if (status === 'EXPIRED') return 'bg-gray-100 text-gray-600 dark:bg-dark-700 dark:text-gray-300'
  return 'bg-blue-100 text-blue-700 dark:bg-blue-400/20 dark:text-blue-200'
}
</script>
