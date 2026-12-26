<template>
  <AppLayout>
    <div class="space-y-6">
      <header class="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 class="text-xl font-semibold text-gray-900 dark:text-white">代理佣金 · 代理商管理</h1>
          <p class="mt-1 text-sm text-gray-500 dark:text-dark-400">
            开通代理档案、设置授权折扣区间、管理报价方案与客户归属。创建后该代理即可登录
            <span class="font-mono text-primary-600 dark:text-primary-400">/agent-commission</span>
            查看自己的工作台。
          </p>
        </div>
        <button class="btn btn-primary" type="button" @click="openCreate">＋ 开通代理</button>
      </header>

      <div v-if="errorMessage" class="card p-4 text-sm text-red-600 dark:text-red-400">
        {{ errorMessage }}
      </div>

      <!-- 代理列表 -->
      <section class="card">
        <header class="flex items-center justify-between border-b border-gray-100 p-5 dark:border-dark-700">
          <div class="flex items-center gap-2 text-sm">
            <label>
              <span class="text-xs text-gray-500 dark:text-dark-400">状态</span>
              <select v-model="filterStatus" class="input ml-1 text-sm" @change="refresh">
                <option value="">全部</option>
                <option value="active">启用</option>
                <option value="paused">暂停</option>
                <option value="terminated">终止</option>
              </select>
            </label>
          </div>
          <button class="btn btn-ghost text-sm" type="button" @click="refresh">刷新</button>
        </header>

        <div class="overflow-x-auto">
          <table class="min-w-full text-sm">
            <thead class="bg-gray-50 text-left text-xs uppercase text-gray-400 dark:bg-dark-800 dark:text-dark-500">
              <tr>
                <th class="px-4 py-2">#ID</th>
                <th class="px-4 py-2">代理</th>
                <th class="px-4 py-2">默认成交</th>
                <th class="px-4 py-2">授权区间</th>
                <th class="px-4 py-2">状态</th>
                <th class="px-4 py-2">创建时间</th>
                <th class="px-4 py-2 text-right">操作</th>
              </tr>
            </thead>
            <tbody>
              <tr v-if="loading">
                <td colspan="7" class="px-4 py-8 text-center text-gray-400">加载中…</td>
              </tr>
              <tr v-else-if="!items.length">
                <td colspan="7" class="px-4 py-8 text-center text-gray-400">
                  还没有代理。点击右上角「＋ 开通代理」创建。
                </td>
              </tr>
              <tr v-for="a in items" :key="a.id" class="border-t border-gray-100 dark:border-dark-700">
                <td class="px-4 py-3 font-mono">#{{ a.id }}</td>
                <td class="px-4 py-3">
                  <div class="font-medium text-gray-900 dark:text-white">{{ a.name }}</div>
                  <div class="text-xs text-gray-500 dark:text-dark-400">
                    user_id {{ a.user_id }} · 合同 {{ a.contract_version }}
                  </div>
                </td>
                <td class="px-4 py-3">{{ formatBpAsDiscount(a.default_sale_rate_bp) }}</td>
                <td class="px-4 py-3">
                  {{ formatBpAsDiscount(a.allow_min_rate_bp) }} ~ {{ formatBpAsDiscount(a.allow_max_rate_bp) }}
                </td>
                <td class="px-4 py-3">
                  <span :class="statusColor(a.status)">{{ statusLabel(a.status) }}</span>
                </td>
                <td class="px-4 py-3 text-xs text-gray-500">{{ formatDate(a.created_at) }}</td>
                <td class="px-4 py-3 text-right">
                  <button class="btn btn-ghost text-xs" @click="openDetail(a)">详情</button>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </section>

      <!-- 开通弹窗 -->
      <div
        v-if="createOpen"
        class="fixed inset-0 z-40 flex items-center justify-center bg-black/40 p-4"
        @click.self="createOpen = false"
      >
        <form class="w-full max-w-md rounded-lg bg-white p-6 shadow-xl dark:bg-dark-800" @submit.prevent="submitCreate">
          <h3 class="text-lg font-semibold text-gray-900 dark:text-white">开通代理商</h3>
          <p class="mt-1 text-xs text-gray-500 dark:text-dark-400">
            服务端会校验平台结算底价（当前 {{ formatBpAsDiscount(baseBp) }}），
            默认成交折扣必须 ≥ 底价且落在授权区间内。
          </p>
          <div class="mt-4 space-y-3">
            <label class="block text-sm">
              <span class="font-medium">目标用户 ID</span>
              <input v-model.number="createForm.user_id" type="number" min="1" required class="input mt-1 w-full" />
              <span class="mt-1 block text-xs text-gray-400">用户必须已经注册；可在用户管理页查到 ID。</span>
            </label>
            <label class="block text-sm">
              <span class="font-medium">代理名称</span>
              <input v-model="createForm.name" required maxlength="30" class="input mt-1 w-full" placeholder="如：北岸科技" />
            </label>
            <div class="grid grid-cols-3 gap-3 text-sm">
              <label class="block">
                <span class="font-medium">授权下限（折）</span>
                <input v-model.number="createForm.minRate" type="number" step="0.01" min="0.1" max="10" required class="input mt-1 w-full" />
              </label>
              <label class="block">
                <span class="font-medium">授权上限（折）</span>
                <input v-model.number="createForm.maxRate" type="number" step="0.01" min="0.1" max="10" required class="input mt-1 w-full" />
              </label>
              <label class="block">
                <span class="font-medium">默认成交（折）</span>
                <input v-model.number="createForm.defaultRate" type="number" step="0.01" min="0.1" max="10" required class="input mt-1 w-full" />
              </label>
            </div>
            <label class="block text-sm">
              <span class="font-medium">合作备注</span>
              <input v-model="createForm.notes" maxlength="200" class="input mt-1 w-full" placeholder="如签约主体、合同编号" />
            </label>
            <p v-if="createError" class="text-sm text-red-500">{{ createError }}</p>
          </div>
          <div class="mt-5 flex justify-end gap-2">
            <button type="button" class="btn btn-ghost" @click="createOpen = false">取消</button>
            <button type="submit" class="btn btn-primary" :disabled="createSubmitting">
              {{ createSubmitting ? '提交中…' : '开通' }}
            </button>
          </div>
        </form>
      </div>

      <!-- 详情弹窗 -->
      <div
        v-if="selected"
        class="fixed inset-0 z-40 flex items-center justify-center bg-black/40 p-4"
        @click.self="selected = null"
      >
        <div class="w-full max-w-3xl rounded-lg bg-white p-6 shadow-xl dark:bg-dark-800 max-h-[90vh] overflow-y-auto">
          <header class="flex items-start justify-between gap-3 border-b border-gray-100 pb-4 dark:border-dark-700">
            <div>
              <h3 class="text-lg font-semibold text-gray-900 dark:text-white">
                #{{ selected.id }} · {{ selected.name }}
                <span class="ml-2 text-sm" :class="statusColor(selected.status)">{{ statusLabel(selected.status) }}</span>
              </h3>
              <p class="mt-1 text-xs text-gray-500 dark:text-dark-400">
                user_id {{ selected.user_id }} · 默认 {{ formatBpAsDiscount(selected.default_sale_rate_bp) }} ·
                授权 {{ formatBpAsDiscount(selected.allow_min_rate_bp) }} ~ {{ formatBpAsDiscount(selected.allow_max_rate_bp) }}
              </p>
            </div>
            <div class="flex items-center gap-2">
              <button
                class="btn btn-secondary text-xs"
                type="button"
                :disabled="selected.status === 'terminated'"
                @click="openEditProfile"
              >编辑档案</button>
              <select
                :value="selected.status"
                class="input text-xs"
                @change="updateStatus(($event.target as HTMLSelectElement).value)"
              >
                <option value="active">启用</option>
                <option value="paused">暂停</option>
                <option value="terminated">终止</option>
              </select>
              <button class="btn btn-ghost text-xs" @click="selected = null">关闭</button>
            </div>
          </header>

          <!-- 报价 -->
          <section class="mt-4">
            <div class="flex items-center justify-between">
              <h4 class="text-sm font-semibold text-gray-700 dark:text-dark-200">报价方案</h4>
              <button class="btn btn-secondary text-xs" type="button" @click="openOfferForm">＋ 代建报价</button>
            </div>
            <table class="mt-2 min-w-full text-xs">
              <thead class="bg-gray-50 text-left uppercase text-gray-400 dark:bg-dark-800">
                <tr>
                  <th class="px-3 py-2">#ID</th>
                  <th class="px-3 py-2">方案名</th>
                  <th class="px-3 py-2">成交</th>
                  <th class="px-3 py-2">使用</th>
                  <th class="px-3 py-2">状态</th>
                  <th class="px-3 py-2 text-right">操作</th>
                </tr>
              </thead>
              <tbody>
                <tr v-if="!offers.length">
                  <td colspan="6" class="px-3 py-4 text-center text-gray-400">暂无报价。</td>
                </tr>
                <tr v-for="o in offers" :key="o.id" class="border-t border-gray-100 dark:border-dark-700">
                  <td class="px-3 py-2 font-mono">#{{ o.id }}</td>
                  <td class="px-3 py-2">{{ o.label }}</td>
                  <td class="px-3 py-2">{{ formatBpAsDiscount(o.sale_rate_bp) }}</td>
                  <td class="px-3 py-2">
                    {{ o.used_count }}<span v-if="o.max_uses"> / {{ o.max_uses }}</span>
                  </td>
                  <td class="px-3 py-2">
                    <span :class="o.status === 'active' ? 'text-primary-600' : 'text-gray-400'">
                      {{ o.status === 'active' ? '可邀请' : '已撤销' }}
                    </span>
                  </td>
                  <td class="px-3 py-2 text-right">
                    <button
                      class="btn btn-ghost text-xs"
                      :disabled="o.status !== 'active'"
                      @click="revokeOffer(o)"
                    >撤销</button>
                  </td>
                </tr>
              </tbody>
            </table>
          </section>

          <!-- 客户 -->
          <section class="mt-6">
            <h4 class="text-sm font-semibold text-gray-700 dark:text-dark-200">已绑定客户</h4>
            <table class="mt-2 min-w-full text-xs">
              <thead class="bg-gray-50 text-left uppercase text-gray-400 dark:bg-dark-800">
                <tr>
                  <th class="px-3 py-2">客户</th>
                  <th class="px-3 py-2">成交折扣</th>
                  <th class="px-3 py-2">归属日期</th>
                  <th class="px-3 py-2 text-right">累计实扣</th>
                  <th class="px-3 py-2 text-right">累计佣金</th>
                </tr>
              </thead>
              <tbody>
                <tr v-if="!customers.length">
                  <td colspan="5" class="px-3 py-4 text-center text-gray-400">暂无归属客户。</td>
                </tr>
                <tr v-for="c in customers" :key="c.customer_user_id" class="border-t border-gray-100 dark:border-dark-700">
                  <td class="px-3 py-2">
                    <div>{{ c.masked_email || `#${c.customer_user_id}` }}</div>
                    <div class="text-[11px] text-gray-400">{{ c.offer_label }}</div>
                  </td>
                  <td class="px-3 py-2">{{ formatBpAsDiscount(c.sale_rate_bp) }}</td>
                  <td class="px-3 py-2">{{ formatDate(c.bound_at) }}</td>
                  <td class="px-3 py-2 text-right">{{ formatCurrency(c.charged_total) }}</td>
                  <td class="px-3 py-2 text-right">{{ formatCurrency(c.commission_total) }}</td>
                </tr>
              </tbody>
            </table>
          </section>

          <!-- 日结 -->
          <section class="mt-6">
            <h4 class="text-sm font-semibold text-gray-700 dark:text-dark-200">最近日结</h4>
            <table class="mt-2 min-w-full text-xs">
              <thead class="bg-gray-50 text-left uppercase text-gray-400 dark:bg-dark-800">
                <tr>
                  <th class="px-3 py-2">消费日</th>
                  <th class="px-3 py-2 text-right">合格实扣</th>
                  <th class="px-3 py-2 text-right">净佣金</th>
                  <th class="px-3 py-2 text-right">笔数</th>
                </tr>
              </thead>
              <tbody>
                <tr v-if="!statements.length">
                  <td colspan="4" class="px-3 py-4 text-center text-gray-400">暂无日结。</td>
                </tr>
                <tr v-for="s in statements" :key="s.id" class="border-t border-gray-100 dark:border-dark-700">
                  <td class="px-3 py-2">{{ formatDate(s.service_day) }}</td>
                  <td class="px-3 py-2 text-right">{{ formatCurrency(s.gross_charged) }}</td>
                  <td class="px-3 py-2 text-right text-primary-600">{{ formatCurrency(s.net_total) }}</td>
                  <td class="px-3 py-2 text-right">{{ s.event_count }}</td>
                </tr>
              </tbody>
            </table>
          </section>
        </div>
      </div>

      <!-- 代建报价 -->
      <div
        v-if="offerFormOpen"
        class="fixed inset-0 z-40 flex items-center justify-center bg-black/40 p-4"
        @click.self="offerFormOpen = false"
      >
        <form class="w-full max-w-md rounded-lg bg-white p-6 shadow-xl dark:bg-dark-800" @submit.prevent="submitOffer">
          <h3 class="text-lg font-semibold text-gray-900 dark:text-white">代建报价方案</h3>
          <p class="mt-1 text-xs text-gray-500 dark:text-dark-400">
            仅在代理不便自助发报价时使用。报价令牌只在创建返回，一次丢失即需要撤销重建。
          </p>
          <div class="mt-4 space-y-3 text-sm">
            <label class="block">
              <span class="font-medium">方案名</span>
              <input v-model="offerForm.label" required maxlength="30" class="input mt-1 w-full" />
            </label>
            <label class="block">
              <span class="font-medium">成交折扣（折）</span>
              <input v-model.number="offerForm.saleRate" type="number" step="0.01" min="0.1" max="10" required class="input mt-1 w-full" />
            </label>
            <label class="block">
              <span class="font-medium">邀请次数上限（0 不限）</span>
              <input v-model.number="offerForm.maxUses" type="number" min="0" step="1" class="input mt-1 w-full" />
            </label>
            <p v-if="offerError" class="text-sm text-red-500">{{ offerError }}</p>
          </div>
          <div class="mt-5 flex justify-end gap-2">
            <button type="button" class="btn btn-ghost" @click="offerFormOpen = false">取消</button>
            <button type="submit" class="btn btn-primary" :disabled="offerSubmitting">
              {{ offerSubmitting ? '提交中…' : '创建' }}
            </button>
          </div>
        </form>
      </div>

      <!-- 编辑代理档案 -->
      <div
        v-if="editOpen"
        class="fixed inset-0 z-40 flex items-center justify-center bg-black/40 p-4"
        @click.self="editOpen = false"
      >
        <form class="w-full max-w-md rounded-lg bg-white p-6 shadow-xl dark:bg-dark-800" @submit.prevent="submitEdit">
          <h3 class="text-lg font-semibold text-gray-900 dark:text-white">编辑代理档案</h3>
          <p class="mt-1 text-xs text-gray-500 dark:text-dark-400">
            服务端会校验平台结算底价（当前 {{ formatBpAsDiscount(baseBp) }}），
            折扣区间必须满足：min ≥ 底价 且 min ≤ default ≤ max。
          </p>
          <div class="mt-4 space-y-3 text-sm">
            <label class="block">
              <span class="font-medium">代理名称</span>
              <input v-model="editForm.name" maxlength="30" class="input mt-1 w-full" />
            </label>
            <div class="grid grid-cols-3 gap-3">
              <label class="block">
                <span class="font-medium">最低折扣（折）</span>
                <input
                  v-model.number="editForm.minRate"
                  type="number"
                  step="0.01"
                  min="0.1"
                  max="10"
                  class="input mt-1 w-full"
                />
              </label>
              <label class="block">
                <span class="font-medium">最高折扣（折）</span>
                <input
                  v-model.number="editForm.maxRate"
                  type="number"
                  step="0.01"
                  min="0.1"
                  max="10"
                  class="input mt-1 w-full"
                />
              </label>
              <label class="block">
                <span class="font-medium">默认成交（折）</span>
                <input
                  v-model.number="editForm.defaultRate"
                  type="number"
                  step="0.01"
                  min="0.1"
                  max="10"
                  class="input mt-1 w-full"
                />
              </label>
            </div>
            <label class="block">
              <span class="font-medium">联系方式</span>
              <input v-model="editForm.contact" maxlength="100" class="input mt-1 w-full" />
            </label>
            <label class="block">
              <span class="font-medium">合同版本</span>
              <input v-model="editForm.contractVersion" maxlength="30" class="input mt-1 w-full" />
            </label>
            <label class="block">
              <span class="font-medium">合作备注</span>
              <input v-model="editForm.notes" maxlength="200" class="input mt-1 w-full" />
            </label>
            <p v-if="editError" class="text-sm text-red-500">{{ editError }}</p>
          </div>
          <div class="mt-5 flex justify-end gap-2">
            <button type="button" class="btn btn-ghost" @click="editOpen = false">取消</button>
            <button type="submit" class="btn btn-primary" :disabled="editSubmitting">
              {{ editSubmitting ? '保存中…' : '保存' }}
            </button>
          </div>
        </form>
      </div>

      <!-- 一次性 token 回显 -->
      <div
        v-if="newInviteLink"
        class="fixed inset-0 z-40 flex items-center justify-center bg-black/40 p-4"
        @click.self="newInviteLink = ''"
      >
        <div class="w-full max-w-xl rounded-lg bg-white p-6 shadow-xl dark:bg-dark-800">
          <h3 class="text-lg font-semibold text-gray-900 dark:text-white">邀请链接已生成</h3>
          <p class="mt-2 text-xs text-amber-600 dark:text-amber-400">
            链接仅此一次展示；关闭后无法再获取，仅能撤销后重新生成。
          </p>
          <div class="mt-4 flex gap-2">
            <input readonly class="input flex-1 font-mono text-xs" :value="newInviteLink" />
            <button type="button" class="btn btn-secondary text-sm" @click="copy(newInviteLink)">复制链接</button>
          </div>
          <div v-if="newAffiliateCode" class="mt-3">
            <p class="mb-1 text-xs text-gray-500 dark:text-dark-400">旧版邀请返利邀请码（与「邀请返利」共用）</p>
            <div class="flex gap-2">
              <input readonly class="input flex-1 font-mono" :value="newAffiliateCode" />
              <button type="button" class="btn btn-secondary text-sm" @click="copy(newAffiliateCode)">复制邀请码</button>
            </div>
          </div>
          <div class="mt-5 flex justify-end">
            <button type="button" class="btn btn-primary" @click="newInviteLink = ''">我知道了</button>
          </div>
        </div>
      </div>
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import AppLayout from '@/components/layout/AppLayout.vue'
import {
  agentCommissionAdminAPI,
  formatBpAsDiscount,
  formatCurrency,
  type Agent,
  type AgentOffer,
  type CustomerSummary,
  type Statement
} from '@/api/agentCommission'

const items = ref<Agent[]>([])
const loading = ref(false)
const filterStatus = ref('')
const errorMessage = ref('')

const createOpen = ref(false)
const createSubmitting = ref(false)
const createError = ref('')
const createForm = reactive({
  user_id: 0,
  name: '',
  minRate: 3,
  maxRate: 5,
  defaultRate: 3.5,
  notes: ''
})
const baseBp = ref(3000)

const selected = ref<Agent | null>(null)
const offers = ref<AgentOffer[]>([])
const customers = ref<CustomerSummary[]>([])
const statements = ref<Statement[]>([])

// V1.2 编辑代理档案
const editOpen = ref(false)
const editSubmitting = ref(false)
const editError = ref('')
const editForm = reactive({
  name: '',
  minRate: 3,
  maxRate: 5,
  defaultRate: 3.5,
  contact: '',
  contractVersion: '',
  notes: ''
})

const offerFormOpen = ref(false)
const offerSubmitting = ref(false)
const offerError = ref('')
const offerForm = reactive({ label: '', saleRate: 3.5, maxUses: 0 })
const newInviteLink = ref('')
const newAffiliateCode = ref('')

onMounted(refresh)

async function refresh() {
  loading.value = true
  errorMessage.value = ''
  try {
    const res = await agentCommissionAdminAPI.listAgents({
      page: 1,
      page_size: 50,
      status: filterStatus.value || undefined
    })
    items.value = res.items || []
  } catch (err: unknown) {
    const anyErr = err as { reason?: string; response?: { data?: { reason?: string } } }
    const reason = anyErr?.reason || anyErr?.response?.data?.reason || ''
    if (reason === 'AGENT_FEATURE_DISABLED') {
      errorMessage.value = '代理佣金功能当前未开启。请在 settings 表中将 agent_commission_enabled 置为 true。'
    } else {
      errorMessage.value = humanizeError(err, '加载代理列表失败')
    }
  } finally {
    loading.value = false
  }
}

function openCreate() {
  createForm.user_id = 0
  createForm.name = ''
  createForm.minRate = baseBp.value / 1000
  createForm.maxRate = 5
  createForm.defaultRate = 3.5
  createForm.notes = ''
  createError.value = ''
  createOpen.value = true
}

async function submitCreate() {
  const minBp = Math.round(createForm.minRate * 1000)
  const maxBp = Math.round(createForm.maxRate * 1000)
  const defBp = Math.round(createForm.defaultRate * 1000)
  if (createForm.user_id <= 0) {
    createError.value = '请填写有效的用户 ID'
    return
  }
  if (!(minBp > 0 && maxBp >= minBp && defBp >= minBp && defBp <= maxBp)) {
    createError.value = '授权区间与默认折扣必须自洽：min ≤ default ≤ max'
    return
  }
  createSubmitting.value = true
  createError.value = ''
  try {
    await agentCommissionAdminAPI.createAgent({
      user_id: createForm.user_id,
      name: createForm.name.trim(),
      allow_min_rate_bp: minBp,
      allow_max_rate_bp: maxBp,
      default_sale_rate_bp: defBp,
      notes: createForm.notes
    })
    createOpen.value = false
    await refresh()
  } catch (err: unknown) {
    createError.value = humanizeError(err, '开通失败')
  } finally {
    createSubmitting.value = false
  }
}

async function openDetail(a: Agent) {
  selected.value = a
  offers.value = []
  customers.value = []
  statements.value = []
  baseBp.value = a.base_rate_bp || baseBp.value
  try {
    const [o, c, s] = await Promise.all([
      agentCommissionAdminAPI.listOffers(a.id),
      agentCommissionAdminAPI.listAgentCustomers(a.id, { page: 1, page_size: 20 }),
      agentCommissionAdminAPI.listAgentStatements(a.id, { page: 1, page_size: 10 })
    ])
    offers.value = o
    customers.value = c.items || []
    statements.value = s.items || []
  } catch (err) {
    errorMessage.value = humanizeError(err, '加载代理详情失败')
  }
}

function openEditProfile() {
  if (!selected.value) return
  const a = selected.value
  editForm.name = a.name
  editForm.minRate = a.allow_min_rate_bp / 1000
  editForm.maxRate = a.allow_max_rate_bp / 1000
  editForm.defaultRate = a.default_sale_rate_bp / 1000
  editForm.contact = a.contact || ''
  editForm.contractVersion = a.contract_version || ''
  editForm.notes = a.notes || ''
  editError.value = ''
  editOpen.value = true
}

async function submitEdit() {
  if (!selected.value) return
  const minBp = Math.round(editForm.minRate * 1000)
  const maxBp = Math.round(editForm.maxRate * 1000)
  const defBp = Math.round(editForm.defaultRate * 1000)
  if (!(minBp > 0 && maxBp >= minBp && defBp >= minBp && defBp <= maxBp)) {
    editError.value = '折扣区间与默认成交必须自洽：min ≤ default ≤ max'
    return
  }
  if (minBp < baseBp.value) {
    editError.value = `最低折扣不能低于平台结算底价 ${formatBpAsDiscount(baseBp.value)}`
    return
  }
  editSubmitting.value = true
  editError.value = ''
  try {
    const updated = await agentCommissionAdminAPI.updateAgent(selected.value.id, {
      name: editForm.name.trim(),
      allow_min_rate_bp: minBp,
      allow_max_rate_bp: maxBp,
      default_sale_rate_bp: defBp,
      contact: editForm.contact,
      contract_version: editForm.contractVersion,
      notes: editForm.notes
    })
    selected.value = updated
    editOpen.value = false
    await refresh()
  } catch (err) {
    editError.value = humanizeError(err, '保存失败')
  } finally {
    editSubmitting.value = false
  }
}

async function updateStatus(value: string) {
  if (!selected.value) return
  if (!['active', 'paused', 'terminated'].includes(value)) return
  try {
    const updated = await agentCommissionAdminAPI.updateStatus(
      selected.value.id,
      value as 'active' | 'paused' | 'terminated'
    )
    selected.value = updated
    await refresh()
  } catch (err) {
    errorMessage.value = humanizeError(err, '状态更新失败')
  }
}

function openOfferForm() {
  offerForm.label = ''
  offerForm.saleRate = selected.value ? selected.value.default_sale_rate_bp / 1000 : 3.5
  offerForm.maxUses = 0
  offerError.value = ''
  offerFormOpen.value = true
}

async function submitOffer() {
  if (!selected.value) return
  const saleBp = Math.round(offerForm.saleRate * 1000)
  if (!offerForm.label.trim()) {
    offerError.value = '请输入方案名'
    return
  }
  if (
    saleBp < selected.value.allow_min_rate_bp ||
    saleBp > selected.value.allow_max_rate_bp
  ) {
    offerError.value = '成交折扣超出授权区间'
    return
  }
  offerSubmitting.value = true
  offerError.value = ''
  try {
    const res = await agentCommissionAdminAPI.createOffer(selected.value.id, {
      label: offerForm.label.trim(),
      sale_rate_bp: saleBp,
      max_uses: offerForm.maxUses || 0
    })
    offerFormOpen.value = false
    newAffiliateCode.value = res.affiliate_code || ''
    const inviteParams = new URLSearchParams({ offer: res.token })
    if (newAffiliateCode.value) inviteParams.set('aff', newAffiliateCode.value)
    newInviteLink.value = `${window.location.origin}/register?${inviteParams.toString()}`
    // refresh offers inline
    offers.value = await agentCommissionAdminAPI.listOffers(selected.value.id)
  } catch (err) {
    offerError.value = humanizeError(err, '创建报价失败')
  } finally {
    offerSubmitting.value = false
  }
}

async function revokeOffer(o: AgentOffer) {
  if (!selected.value) return
  if (!confirm(`撤销「${o.label}」？已绑定客户不受影响，新的使用请求将被拒绝。`)) return
  try {
    await agentCommissionAdminAPI.revokeOffer(selected.value.id, o.id)
    offers.value = await agentCommissionAdminAPI.listOffers(selected.value.id)
  } catch (err) {
    errorMessage.value = humanizeError(err, '撤销报价失败')
  }
}

async function copy(text: string) {
  try {
    await navigator.clipboard.writeText(text)
  } catch {
    const input = document.createElement('input')
    input.value = text
    document.body.appendChild(input)
    input.select()
    try {
      document.execCommand('copy')
    } finally {
      document.body.removeChild(input)
    }
  }
}

function statusLabel(s: string): string {
  return { active: '启用', paused: '暂停', terminated: '终止' }[s] || s
}

function statusColor(s: string): string {
  return s === 'active' ? 'text-primary-600' : s === 'paused' ? 'text-amber-500' : 'text-gray-400'
}

function formatDate(input: string): string {
  if (!input) return '—'
  try {
    return new Date(input).toLocaleDateString('zh-CN')
  } catch {
    return input
  }
}

function humanizeError(err: unknown, fallback: string): string {
  const anyErr = err as { response?: { data?: { message?: string } }; message?: string }
  return anyErr?.response?.data?.message || anyErr?.message || fallback
}
</script>
