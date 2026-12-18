<template>
  <AppLayout>
    <div class="space-y-6">
      <header class="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 class="text-xl font-semibold text-gray-900 dark:text-white">代理佣金 · 提现受理</h1>
          <p class="mt-1 text-sm text-gray-500 dark:text-dark-400">
            客服通过微信核实身份后在此登记工单；内部审核与财务核销由状态机驱动，未通过不占用代理余额。
          </p>
        </div>
        <button class="btn btn-primary" type="button" @click="openIntakeForm">＋ 客服登记</button>
      </header>

      <div v-if="errorMessage" class="card p-4 text-sm text-red-600 dark:text-red-400">{{ errorMessage }}</div>

      <section class="card">
        <header class="flex flex-wrap items-center justify-between gap-3 border-b border-gray-100 p-5 dark:border-dark-700">
          <div class="flex flex-wrap items-center gap-2 text-sm">
            <label>
              <span class="text-xs text-gray-500 dark:text-dark-400">状态</span>
              <select v-model="filters.state" class="input ml-1 text-sm" @change="refresh">
                <option value="">全部</option>
                <option v-for="s in allStates" :key="s" :value="s">{{ s }}</option>
              </select>
            </label>
            <label>
              <span class="text-xs text-gray-500 dark:text-dark-400">代理 ID</span>
              <input
                v-model.number="filters.agentId"
                type="number"
                min="0"
                class="input ml-1 w-24 text-sm"
                placeholder="全部"
                @change="refresh"
              />
            </label>
          </div>
          <button class="btn btn-ghost text-sm" type="button" @click="refresh">刷新</button>
        </header>

        <div class="overflow-x-auto">
          <table class="min-w-full text-sm">
            <thead class="bg-gray-50 text-left text-xs uppercase text-gray-400 dark:bg-dark-800 dark:text-dark-500">
              <tr>
                <th class="px-4 py-2">受理编号</th>
                <th class="px-4 py-2">代理</th>
                <th class="px-4 py-2 text-right">金额</th>
                <th class="px-4 py-2">状态</th>
                <th class="px-4 py-2">更新时间</th>
                <th class="px-4 py-2 text-right">操作</th>
              </tr>
            </thead>
            <tbody>
              <tr v-if="loading">
                <td colspan="6" class="px-4 py-8 text-center text-gray-400">加载中…</td>
              </tr>
              <tr v-else-if="!items.length">
                <td colspan="6" class="px-4 py-8 text-center text-gray-400">暂无提现工单。</td>
              </tr>
              <tr v-for="ticket in items" :key="ticket.id" class="border-t border-gray-100 dark:border-dark-700">
                <td class="px-4 py-3 font-mono">{{ ticket.ticket }}</td>
                <td class="px-4 py-3">#{{ ticket.agent_id }}</td>
                <td class="px-4 py-3 text-right">{{ formatCurrency(ticket.amount, ticket.currency) }}</td>
                <td class="px-4 py-3">
                  <span :class="stateColor(ticket.state)">{{ ticket.state }}</span>
                </td>
                <td class="px-4 py-3 text-gray-500">{{ formatDateTime(ticket.updated_at) }}</td>
                <td class="px-4 py-3 text-right">
                  <button class="btn btn-ghost text-xs" @click="openDetail(ticket)">查看 · 推进</button>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </section>

      <!-- 登记 -->
      <div
        v-if="intakeOpen"
        class="fixed inset-0 z-40 flex items-center justify-center bg-black/40 p-4"
        @click.self="intakeOpen = false"
      >
        <form class="w-full max-w-md rounded-lg bg-white p-6 shadow-xl dark:bg-dark-800" @submit.prevent="submitIntake">
          <h3 class="text-lg font-semibold text-gray-900 dark:text-white">客服登记工单</h3>
          <p class="mt-1 text-xs text-gray-500 dark:text-dark-400">登记后进入「待审核」，不占用余额；核验通过才会占用。</p>
          <div class="mt-4 space-y-3">
            <label class="block text-sm">
              <span class="font-medium">受理编号</span>
              <input v-model="intakeForm.ticket" required maxlength="28" class="input mt-1 w-full" placeholder="如 WX-002" />
            </label>
            <label class="block text-sm">
              <span class="font-medium">代理 ID</span>
              <input v-model.number="intakeForm.agent_id" type="number" min="1" required class="input mt-1 w-full" />
            </label>
            <label class="block text-sm">
              <span class="font-medium">金额（USD）</span>
              <input v-model.number="intakeForm.amount" type="number" min="0.01" step="0.01" required class="input mt-1 w-full" />
            </label>
            <label class="block text-sm">
              <span class="font-medium">内部备注</span>
              <input v-model="intakeForm.memo" maxlength="200" class="input mt-1 w-full" placeholder="例如：微信核验代理身份已完成" />
            </label>
            <p v-if="intakeError" class="text-sm text-red-500">{{ intakeError }}</p>
          </div>
          <div class="mt-5 flex justify-end gap-2">
            <button type="button" class="btn btn-ghost" @click="intakeOpen = false">取消</button>
            <button type="submit" class="btn btn-primary" :disabled="intakeSubmitting">登记并送审</button>
          </div>
        </form>
      </div>

      <!-- 工单详情 -->
      <div
        v-if="selected"
        class="fixed inset-0 z-40 flex items-center justify-center bg-black/40 p-4"
        @click.self="selected = null"
      >
        <div class="w-full max-w-xl rounded-lg bg-white p-6 shadow-xl dark:bg-dark-800">
          <header class="mb-3 flex items-start justify-between gap-3">
            <div>
              <h3 class="text-lg font-semibold text-gray-900 dark:text-white">
                工单 {{ selected.ticket }}
                <span class="ml-2 text-sm" :class="stateColor(selected.state)">{{ selected.state }}</span>
              </h3>
              <p class="mt-1 text-xs text-gray-500 dark:text-dark-400">
                代理 #{{ selected.agent_id }} · {{ formatCurrency(selected.amount, selected.currency) }}
                · 创建于 {{ formatDateTime(selected.created_at) }}
              </p>
            </div>
            <button class="btn btn-ghost text-xs" @click="selected = null">关闭</button>
          </header>

          <ul class="max-h-56 space-y-2 overflow-y-auto border-t border-gray-100 py-3 text-sm dark:border-dark-700">
            <li v-for="ev in events" :key="ev.id" class="rounded bg-gray-50 p-2 dark:bg-dark-700">
              <div class="flex items-center justify-between text-xs text-gray-500 dark:text-dark-400">
                <span>{{ formatDateTime(ev.created_at) }}</span>
                <span>{{ ev.actor_role || '—' }}</span>
              </div>
              <div class="mt-1 text-sm">
                <span class="font-mono text-gray-400">{{ ev.from_state || '—' }} → </span>
                <span :class="stateColor(ev.to_state)">{{ ev.to_state }}</span>
              </div>
              <div v-if="ev.memo" class="mt-1 text-xs text-gray-500 dark:text-dark-400">{{ ev.memo }}</div>
            </li>
          </ul>

          <div v-if="nextStates.length" class="mt-4 border-t border-gray-100 pt-4 text-sm dark:border-dark-700">
            <label class="block">
              <span class="font-medium">下一步</span>
              <select v-model="transitionForm.to_state" class="input mt-1 w-full">
                <option v-for="s in nextStates" :key="s" :value="s">{{ s }}</option>
              </select>
            </label>
            <label v-if="transitionForm.to_state === '已支付'" class="mt-3 block">
              <span class="font-medium">外部付款凭证号</span>
              <input v-model="transitionForm.external_ref" required maxlength="40" class="input mt-1 w-full" />
            </label>
            <label class="mt-3 block">
              <span class="font-medium">内部说明</span>
              <input v-model="transitionForm.memo" maxlength="200" class="input mt-1 w-full" />
            </label>
            <p v-if="transitionError" class="mt-2 text-sm text-red-500">{{ transitionError }}</p>
            <div class="mt-4 flex justify-end gap-2">
              <button type="button" class="btn btn-ghost" @click="selected = null">取消</button>
              <button type="button" class="btn btn-primary" :disabled="transitionSubmitting" @click="submitTransition">
                确认推进
              </button>
            </div>
          </div>
          <p v-else class="mt-4 text-sm text-gray-500 dark:text-dark-400">当前状态为终态，不可继续推进。</p>
        </div>
      </div>
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import AppLayout from '@/components/layout/AppLayout.vue'
import {
  agentCommissionAdminAPI,
  formatCurrency,
  type WithdrawalTicket,
  type WithdrawalEvent
} from '@/api/agentCommission'

const allStates = [
  '待审核', '待补件', '暂缓', '驳回', '已撤回',
  '批准待付', '付款中', '结果未知', '已支付', '确认未付'
]

const allowed: Record<string, string[]> = {
  待审核: ['批准待付', '待补件', '暂缓', '驳回', '已撤回'],
  待补件: ['待审核', '驳回', '已撤回'],
  暂缓: ['待审核', '驳回', '已撤回'],
  批准待付: ['付款中', '确认未付'],
  付款中: ['已支付', '结果未知', '确认未付'],
  结果未知: ['已支付', '确认未付']
}

const items = ref<WithdrawalTicket[]>([])
const events = ref<WithdrawalEvent[]>([])
const loading = ref(false)
const errorMessage = ref('')

const filters = reactive({ state: '', agentId: 0 })
const intakeOpen = ref(false)
const intakeSubmitting = ref(false)
const intakeError = ref('')
const intakeForm = reactive({ ticket: '', agent_id: 0, amount: 0, memo: '' })

const selected = ref<WithdrawalTicket | null>(null)
const transitionForm = reactive({ to_state: '', external_ref: '', memo: '' })
const transitionError = ref('')
const transitionSubmitting = ref(false)

const nextStates = computed(() => (selected.value ? allowed[selected.value.state] || [] : []))

onMounted(refresh)

async function refresh() {
  loading.value = true
  errorMessage.value = ''
  try {
    const res = await agentCommissionAdminAPI.listWithdrawals({
      page: 1,
      page_size: 50,
      state: filters.state || undefined,
      agent_id: filters.agentId || undefined
    })
    items.value = res.items || []
  } catch (err: unknown) {
    errorMessage.value = humanizeError(err, '加载工单失败')
  } finally {
    loading.value = false
  }
}

function openIntakeForm() {
  intakeForm.ticket = ''
  intakeForm.agent_id = 0
  intakeForm.amount = 0
  intakeForm.memo = ''
  intakeError.value = ''
  intakeOpen.value = true
}

async function submitIntake() {
  intakeSubmitting.value = true
  intakeError.value = ''
  try {
    await agentCommissionAdminAPI.registerWithdrawal({
      ticket: intakeForm.ticket.trim(),
      agent_id: intakeForm.agent_id,
      amount: intakeForm.amount,
      memo: intakeForm.memo
    })
    intakeOpen.value = false
    await refresh()
  } catch (err: unknown) {
    intakeError.value = humanizeError(err, '登记失败')
  } finally {
    intakeSubmitting.value = false
  }
}

async function openDetail(ticket: WithdrawalTicket) {
  selected.value = ticket
  transitionForm.to_state = (allowed[ticket.state] || [])[0] || ''
  transitionForm.external_ref = ''
  transitionForm.memo = ''
  transitionError.value = ''
  try {
    events.value = await agentCommissionAdminAPI.getWithdrawalEvents(ticket.id)
  } catch {
    events.value = []
  }
}

async function submitTransition() {
  if (!selected.value) return
  transitionSubmitting.value = true
  transitionError.value = ''
  try {
    const updated = await agentCommissionAdminAPI.transitionWithdrawal(selected.value.id, {
      to_state: transitionForm.to_state,
      memo: transitionForm.memo,
      external_ref: transitionForm.external_ref
    })
    selected.value = updated
    transitionForm.to_state = (allowed[updated.state] || [])[0] || ''
    events.value = await agentCommissionAdminAPI.getWithdrawalEvents(updated.id)
    await refresh()
  } catch (err: unknown) {
    transitionError.value = humanizeError(err, '推进失败')
  } finally {
    transitionSubmitting.value = false
  }
}

function stateColor(state: string): string {
  switch (state) {
    case '已支付':
      return 'text-primary-600'
    case '驳回':
    case '确认未付':
      return 'text-red-500'
    case '暂缓':
    case '待补件':
    case '结果未知':
      return 'text-amber-500'
    case '批准待付':
    case '付款中':
      return 'text-blue-500'
    default:
      return 'text-gray-600'
  }
}

function formatDateTime(input: string): string {
  if (!input) return '—'
  try {
    return new Date(input).toLocaleString('zh-CN')
  } catch {
    return input
  }
}

function humanizeError(err: unknown, fallback: string): string {
  const anyErr = err as { response?: { data?: { message?: string } }; message?: string }
  return anyErr?.response?.data?.message || anyErr?.message || fallback
}
</script>
