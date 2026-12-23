<template>
  <section class="card" aria-labelledby="agent-customers-title">
    <header class="flex flex-wrap items-center justify-between gap-3 border-b border-gray-100 p-5 dark:border-dark-700">
      <div>
        <h2 id="agent-customers-title" class="text-base font-semibold text-gray-900 dark:text-white">受邀客户</h2>
        <p class="mt-1 text-xs text-gray-500 dark:text-dark-400">仅可调整仍有效的邀请绑定。保存后启用客户折扣计费，仅影响后续标准文本 / Token 余额消费，历史不变。</p>
      </div>
      <button type="button" class="btn btn-secondary min-h-11 text-sm" :disabled="listLoading || submitting" @click="loadCustomers()">刷新客户</button>
    </header>
    <p v-if="successMessage" role="status" class="px-5 pt-4 text-sm text-primary-600 dark:text-primary-400">{{ successMessage }}</p>
    <p v-if="listError" role="alert" class="p-5 text-sm text-red-600 dark:text-red-400">{{ listError }}</p>
    <div class="overflow-x-auto" :aria-busy="listLoading">
      <table class="min-w-full text-sm">
        <thead class="bg-gray-50 text-left text-xs text-gray-400 dark:bg-dark-800 dark:text-dark-500">
          <tr>
            <th scope="col" class="px-4 py-2">客户</th>
            <th scope="col" class="px-4 py-2">邀请方案</th>
            <th scope="col" class="px-4 py-2">当前折扣</th>
            <th scope="col" class="px-4 py-2">绑定时间</th>
            <th scope="col" class="px-4 py-2 text-right">操作</th>
          </tr>
        </thead>
        <tbody>
          <tr v-if="listLoading && !customers.length"><td colspan="5" class="px-4 py-6 text-center text-gray-500" role="status">正在加载客户…</td></tr>
          <tr v-else-if="!customers.length && !listError"><td colspan="5" class="px-4 py-6 text-center text-gray-400 dark:text-dark-500">暂无受邀客户。分享报价邀请链接后，完成注册的客户将显示在这里。</td></tr>
          <template v-else>
            <tr v-for="customer in customers" :key="customer.customer_user_id" class="border-t border-gray-100 dark:border-dark-700">
              <td class="px-4 py-3 text-gray-900 dark:text-white">{{ customer.masked_email }}<span class="block text-xs text-gray-500">客户 #{{ customer.customer_user_id }}</span></td>
              <td class="px-4 py-3">{{ customer.offer_label || '—' }}</td>
              <td class="whitespace-nowrap px-4 py-3 tabular-nums">{{ discount(customer.sale_rate_bp) }}<span class="block text-xs text-gray-500">{{ customer.customer_rate_managed ? '折扣计费已启用' : '邀请记录 · 尚未启用折扣计费' }}</span></td>
              <td class="whitespace-nowrap px-4 py-3">{{ formatDate(customer.bound_at) }}</td>
              <td class="px-4 py-3 text-right">
                <button v-if="isEditable(customer)" type="button" class="btn btn-ghost min-h-11 whitespace-nowrap text-xs" :aria-disabled="!!listError || submitting || listLoading" :aria-label="`调整客户 ${customer.masked_email}（${customer.customer_user_id}）的折扣`" @click="openEditor(customer)">调整折扣</button>
                <span v-else class="whitespace-nowrap text-xs text-gray-500 dark:text-dark-400">{{ customer.ended_at ? '绑定已结束' : '当前不可调整' }}</span>
              </td>
            </tr>
          </template>
        </tbody>
      </table>
    </div>
    <footer class="flex flex-wrap items-center justify-between gap-3 border-t border-gray-100 p-4 text-sm dark:border-dark-700">
      <span class="text-gray-500 dark:text-dark-400">共 {{ total }} 位客户 · 第 {{ page }} 页</span>
      <div class="flex gap-2">
        <button type="button" class="btn btn-ghost min-h-11" :disabled="page <= 1 || listLoading || submitting" @click="loadCustomers(page - 1)">上一页</button>
        <button type="button" class="btn btn-ghost min-h-11" :disabled="page * pageSize >= total || listLoading || submitting" @click="loadCustomers(page + 1)">下一页</button>
      </div>
    </footer>
  </section>

  <BaseDialog :show="!!selected" title="调整客户折扣" width="narrow" :show-close-button="false" :close-on-escape="!submitting" @close="closeEditor">
    <form v-if="selected" ref="formRef" class="space-y-4" :aria-busy="submitting" novalidate @submit.prevent="submitRate" @keydown.tab="trapFocus">
      <p class="break-all text-sm text-gray-700 dark:text-dark-200">{{ selected.masked_email }} · 客户 #{{ selected.customer_user_id }}</p>
      <dl class="space-y-2 rounded-lg bg-gray-50 p-3 text-sm dark:bg-dark-700">
        <div class="flex justify-between gap-3"><dt>{{ selected.customer_rate_managed ? '当前折扣' : '邀请记录折扣（未启用）' }}</dt><dd class="tabular-nums">{{ discount(selected.sale_rate_bp) }}</dd></div>
        <div class="flex justify-between gap-3"><dt>代理授权范围</dt><dd class="tabular-nums">{{ discount(currentAgent.allow_min_rate_bp) }} ~ {{ discount(currentAgent.allow_max_rate_bp) }}</dd></div>
        <div class="flex justify-between gap-3"><dt>本次可调整范围</dt><dd class="tabular-nums">{{ discount(selected.effective_min_rate_bp) }} ~ {{ discount(selected.effective_max_rate_bp) }}</dd></div>
      </dl>
      <p id="customer-rate-hint" class="text-xs text-gray-500 dark:text-dark-400">可调整范围已考虑代理授权、平台全局限制与绑定成本底价。输入折数，最多 3 位小数，例如 3.501 折。</p>
      <div>
        <label for="customer-rate-input" class="mb-1 block text-sm font-medium text-gray-700 dark:text-dark-200">新折扣（折）</label>
        <input id="customer-rate-input" ref="rateInput" v-model="proposedDiscount" name="customer_discount" type="text" inputmode="decimal" autocomplete="off" required class="input w-full text-base sm:text-sm" :disabled="submitting || needsRefresh" :aria-invalid="!!fieldError" aria-describedby="customer-rate-hint customer-rate-error customer-rate-effect" @input="fieldError = ''" />
        <p v-if="fieldError" id="customer-rate-error" role="alert" class="mt-2 text-sm text-red-600 dark:text-red-400">{{ fieldError }}</p>
      </div>
      <p id="customer-rate-effect" class="text-sm text-gray-600 dark:text-dark-300">保存后启用此客户的折扣计费，按请求开始时的折扣计算，仅适用于标准文本 / Token 余额消费。修改后新请求生效，进行中的请求沿用已确定折扣。历史用量、账单与佣金不重算。</p>
      <p class="text-xs text-gray-500 dark:text-dark-400">订阅消费，以及独立定价的图片、视频、音频、搜索与缓存存储费用不受影响。简易模式与启用 OpenAI Free Fast 的分组不适用此折扣。</p>
      <label v-if="!selected.customer_rate_managed" class="flex items-start gap-2 text-sm text-gray-700 dark:text-dark-200">
        <input v-model="activationConfirmed" type="checkbox" class="mt-1" :disabled="submitting || needsRefresh" aria-describedby="customer-rate-message" />
        <span>我确认启用此客户的折扣计费，即使折数不变，也将改变后续适用消费的计费方式。</span>
      </label>
      <p v-if="formMessage" id="customer-rate-message" role="alert" class="text-sm text-amber-700 dark:text-amber-400">{{ formMessage }}</p>
      <div class="flex flex-wrap justify-end gap-2">
        <button ref="cancelButton" type="button" class="btn btn-ghost min-h-11" :aria-disabled="submitting" @click="closeEditor">取消</button>
        <button v-if="needsRefresh" type="button" class="btn btn-secondary min-h-11" :disabled="submitting" @click="refreshEditor">刷新客户信息</button>
        <button type="submit" class="btn btn-primary min-h-11" :disabled="submitting || needsRefresh || !isEditable(selected)">{{ submitting ? '保存中…' : selected.customer_rate_managed ? '保存折扣' : '保存并启用折扣计费' }}</button>
      </div>
    </form>
  </BaseDialog>
</template>

<script setup lang="ts">
import { nextTick, onMounted, ref, watch } from 'vue'
import BaseDialog from '@/components/common/BaseDialog.vue'
import { agentCommissionAPI, type Agent, type CustomerSummary } from '@/api/agentCommission'
import { basisPointsToDiscount, discountToBasisPoints, validRateBounds } from '@/utils/agentCustomerRate'

const props = defineProps<{ agent: Agent }>()
const emit = defineEmits<{ 'agent-refreshed': [agent: Agent] }>()
const currentAgent = ref(props.agent)
watch(() => props.agent, value => { currentAgent.value = value })
const customers = ref<CustomerSummary[]>([])
const total = ref(0)
const page = ref(1)
const pageSize = 10
const listLoading = ref(false)
const listError = ref('')
const successMessage = ref('')
const selected = ref<CustomerSummary | null>(null)
const proposedDiscount = ref('')
const fieldError = ref('')
const formMessage = ref('')
const submitting = ref(false)
const needsRefresh = ref(false)
const activationConfirmed = ref(false)
const formRef = ref<HTMLFormElement | null>(null)
const rateInput = ref<HTMLInputElement | null>(null)
const cancelButton = ref<HTMLButtonElement | null>(null)
watch(submitting, async busy => {
  if (busy) {
    await nextTick()
    cancelButton.value?.focus()
  }
})

const discount = (bp: number) => Number.isInteger(bp) ? `${basisPointsToDiscount(bp)} 折` : '暂不可用'
const formatDate = (date: string) => date ? new Date(date).toLocaleDateString('zh-CN') : '—'
const isEditable = (row: CustomerSummary) => currentAgent.value.status === 'active' && row.can_edit_rate === true && row.source === 'register' && row.ended_at === null && validRateBounds(row.effective_min_rate_bp, row.effective_max_rate_bp)

onMounted(() => { void loadCustomers() })

async function loadCustomers(targetPage = page.value) {
  if (listLoading.value) return
  listLoading.value = true
  listError.value = ''
  try {
    const result = await agentCommissionAPI.listCustomers({ page: targetPage, page_size: pageSize })
    customers.value = result.items || []
    total.value = result.total
    page.value = targetPage
  } catch {
    listError.value = '客户列表加载失败，请点击“刷新客户”重试。'
  } finally {
    listLoading.value = false
  }
}

function openEditor(row: CustomerSummary) {
  if (!isEditable(row) || submitting.value || listLoading.value || listError.value) return
  selected.value = { ...row }
  proposedDiscount.value = basisPointsToDiscount(row.sale_rate_bp)
  fieldError.value = ''
  formMessage.value = ''
  successMessage.value = ''
  needsRefresh.value = false
  activationConfirmed.value = false
}

function closeEditor() {
  if (!submitting.value) selected.value = null
}

function trapFocus(event: KeyboardEvent) {
  const elements = Array.from(formRef.value?.querySelectorAll<HTMLElement>('input:not(:disabled), button:not(:disabled)') || [])
  const first = elements[0]
  const last = elements[elements.length - 1]
  if (event.shiftKey && document.activeElement === first) {
    event.preventDefault()
    last?.focus()
  } else if (!event.shiftKey && document.activeElement === last) {
    event.preventDefault()
    first?.focus()
  } else if (!elements.length) {
    event.preventDefault()
  }
}

async function refreshEditor() {
  if (submitting.value || !selected.value) return
  submitting.value = true
  needsRefresh.value = true
  try {
    await refreshEditorData()
  } finally {
    submitting.value = false
  }
}

async function refreshEditorData() {
  try {
    const [agent, result] = await Promise.all([
      agentCommissionAPI.getSelf(),
      agentCommissionAPI.listCustomers({ page: page.value, page_size: pageSize })
    ])
    currentAgent.value = agent
    emit('agent-refreshed', agent)
    customers.value = result.items || []
    total.value = result.total
    listError.value = ''
    const fresh = customers.value.find(row => row.customer_user_id === selected.value?.customer_user_id)
    if (!fresh || !isEditable(fresh)) {
      formMessage.value = '该客户当前不可调整折扣，请关闭弹窗并检查最新绑定状态。'
      needsRefresh.value = true
      return
    }
    selected.value = { ...fresh }
    needsRefresh.value = false
    formMessage.value = '客户折扣或授权信息已更新。已刷新当前折扣与范围，请核对新折扣后再次保存。'
  } catch {
    needsRefresh.value = true
    formMessage.value = '无法获取最新客户或授权信息。为避免覆盖其他修改，请刷新成功后再保存。'
  }
}

async function submitRate() {
  if (submitting.value || needsRefresh.value || !selected.value || !isEditable(selected.value)) return
  const bp = discountToBasisPoints(proposedDiscount.value)
  if (bp === null) fieldError.value = '请输入大于 0 且不超过 10 的折数，最多 3 位小数，不支持百分号或科学计数法。'
  else if (bp < selected.value.effective_min_rate_bp || bp > selected.value.effective_max_rate_bp) fieldError.value = `新折扣必须在 ${discount(selected.value.effective_min_rate_bp)} ~ ${discount(selected.value.effective_max_rate_bp)} 之间。`
  else if (bp === selected.value.sale_rate_bp && selected.value.customer_rate_managed) fieldError.value = '新折扣与当前折扣相同，请修改后保存。'
  else fieldError.value = ''
  if (fieldError.value || bp === null) {
    await nextTick()
    rateInput.value?.focus()
    return
  }
  if (!selected.value.customer_rate_managed && !activationConfirmed.value) {
    formMessage.value = '请先勾选确认启用折扣计费，再保存。'
    formRef.value?.querySelector<HTMLInputElement>('input[type="checkbox"]')?.focus()
    return
  }
  submitting.value = true
  formMessage.value = ''
  try {
    const result = await agentCommissionAPI.updateCustomerRate(selected.value.customer_user_id, {
      sale_rate_bp: bp,
      expected_sale_rate_bp: selected.value.sale_rate_bp
    })
    successMessage.value = `客户 #${result.customer_user_id} 的折扣已更新为 ${discount(result.sale_rate_bp)}，折扣计费已启用，仅对后续适用消费生效。`
    selected.value = null
    await loadCustomers()
  } catch (error: unknown) {
    const err = error as { reason?: string; response?: { data?: { reason?: string } } }
    const reason = err.reason || err.response?.data?.reason || ''
    if (['AGENT_RATE_CONFLICT', 'AGENT_RATE_OUT_OF_RANGE', 'AGENT_INACTIVE', 'AGENT_CUSTOMER_NOT_EDITABLE', 'AGENT_FEATURE_DISABLED', 'AGENT_BINDING_NOT_FOUND'].includes(reason)) {
      needsRefresh.value = true
      await refreshEditorData()
    } else {
      formMessage.value = '保存失败，修改尚未确认。请检查网络后重试；如上次请求已生效，系统会先刷新最新折扣。'
    }
  } finally {
    submitting.value = false
  }
}
</script>
