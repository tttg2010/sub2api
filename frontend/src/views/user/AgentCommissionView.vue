<template>
  <AppLayout>
    <div class="space-y-6">
      <!-- 顶部加载/错误/未开通 -->
      <div v-if="loading" class="flex justify-center py-12">
        <div class="h-8 w-8 animate-spin rounded-full border-2 border-primary-500 border-t-transparent"></div>
      </div>

      <!-- 未开通代理档案：友好空态 -->
      <div v-else-if="notAnAgent" class="card p-8 text-center">
        <div class="mx-auto flex h-14 w-14 items-center justify-center rounded-full bg-primary-50 text-primary-500 dark:bg-primary-900/20">
          <svg class="h-7 w-7" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round">
            <path d="M16 21v-2a4 4 0 0 0-4-4H6a4 4 0 0 0-4 4v2"/><circle cx="9" cy="7" r="4"/><path d="M22 11h-6M19 8v6"/>
          </svg>
        </div>
        <h2 class="mt-4 text-lg font-semibold text-gray-900 dark:text-white">当前账号还不是代理商</h2>
        <p class="mx-auto mt-2 max-w-md text-sm text-gray-500 dark:text-dark-400">
          代理佣金工作台只对已开通代理档案的账号显示。想申请成为代理商，请联系平台运营。
        </p>
      </div>

      <div v-else-if="errorMessage" class="card p-6 text-sm text-red-600 dark:text-red-400">
        {{ errorMessage }}
      </div>

      <template v-else-if="agent">
        <!-- 核心指标 -->
        <section class="grid gap-4 sm:grid-cols-3">
          <div class="card p-5">
            <p class="text-sm text-gray-500 dark:text-dark-400">可用佣金</p>
            <p class="mt-2 text-2xl font-semibold text-primary-600 dark:text-primary-400">
              {{ formatCurrency(wallet?.available || 0) }}
            </p>
            <p class="mt-1 text-xs text-gray-400 dark:text-dark-500">T+1 结算入账</p>
          </div>
          <div class="card p-5">
            <p class="text-sm text-gray-500 dark:text-dark-400">提现占用</p>
            <p class="mt-2 text-2xl font-semibold text-gray-900 dark:text-white">
              {{ formatCurrency(wallet?.held || 0) }}
            </p>
            <p class="mt-1 text-xs text-gray-400 dark:text-dark-500">审核通过后占用</p>
          </div>
          <div class="card p-5">
            <p class="text-sm text-gray-500 dark:text-dark-400">累计已付</p>
            <p class="mt-2 text-2xl font-semibold text-gray-900 dark:text-white">
              {{ formatCurrency(wallet?.paid || 0) }}
            </p>
            <p class="mt-1 text-xs text-gray-400 dark:text-dark-500">财务核销后计入</p>
          </div>
        </section>

        <!-- V1.2 近 10 分钟实时佣金 -->
        <section class="card">
          <header class="flex flex-wrap items-center justify-between gap-3 border-b border-gray-100 p-5 dark:border-dark-700">
            <div>
              <h2 class="text-base font-semibold text-gray-900 dark:text-white">
                近 {{ recent?.window_minutes || windowMinutes }} 分钟实时佣金
                <span
                  class="ml-2 inline-block h-2 w-2 rounded-full"
                  :class="recentLoading ? 'bg-amber-400 animate-pulse' : 'bg-primary-500'"
                  :title="recentLoading ? '加载中' : '实时'"
                ></span>
              </h2>
              <p class="mt-1 text-xs text-gray-500 dark:text-dark-400">
                每 30 秒自动刷新。待入账部分会在次日 10:00 北京时间自动日结进可用余额。
              </p>
            </div>
            <div class="flex items-center gap-2 text-xs">
              <label class="text-gray-500 dark:text-dark-400">窗口</label>
              <select v-model.number="windowMinutes" class="input text-xs" @change="refreshRecent">
                <option :value="10">10 分钟</option>
                <option :value="30">30 分钟</option>
                <option :value="60">1 小时</option>
                <option :value="360">6 小时</option>
                <option :value="1440">24 小时</option>
              </select>
              <button class="btn btn-ghost text-xs" type="button" @click="refreshRecent">刷新</button>
            </div>
          </header>
          <div class="grid gap-4 border-b border-gray-100 p-5 dark:border-dark-700 sm:grid-cols-4">
            <div>
              <p class="text-xs text-gray-500 dark:text-dark-400">笔数</p>
              <p class="mt-1 text-lg font-semibold text-gray-900 dark:text-white">
                {{ recent?.event_count ?? 0 }}
              </p>
            </div>
            <div>
              <p class="text-xs text-gray-500 dark:text-dark-400">客户实扣</p>
              <p class="mt-1 text-lg font-semibold text-gray-900 dark:text-white">
                {{ formatCurrency(recent?.charged_total || 0) }}
              </p>
            </div>
            <div>
              <p class="text-xs text-gray-500 dark:text-dark-400">待入账佣金</p>
              <p class="mt-1 text-lg font-semibold text-primary-600 dark:text-primary-400">
                {{ formatCurrency(recent?.eligible_commission || 0) }}
              </p>
              <p v-if="recent && recent.held_commission > 0" class="text-[11px] text-amber-500">
                另挂起 {{ formatCurrency(recent.held_commission) }}
              </p>
            </div>
            <div>
              <p class="text-xs text-gray-500 dark:text-dark-400">本窗口已入账</p>
              <p class="mt-1 text-lg font-semibold text-gray-900 dark:text-white">
                {{ formatCurrency(recent?.posted_commission || 0) }}
              </p>
            </div>
          </div>
          <div class="overflow-x-auto">
            <table class="min-w-full text-sm">
              <thead class="bg-gray-50 text-left text-xs uppercase text-gray-400 dark:bg-dark-800 dark:text-dark-500">
                <tr>
                  <th class="px-4 py-2">时间</th>
                  <th class="px-4 py-2">客户</th>
                  <th class="px-4 py-2">成交折扣</th>
                  <th class="px-4 py-2 text-right">实扣 ({{ (recent?.events[0]?.currency) || 'USD' }})</th>
                  <th class="px-4 py-2 text-right">佣金</th>
                  <th class="px-4 py-2">状态</th>
                </tr>
              </thead>
              <tbody>
                <tr v-if="!recent || !recent.events.length">
                  <td colspan="6" class="px-4 py-6 text-center text-gray-400 dark:text-dark-500">
                    最近 {{ recent?.window_minutes || windowMinutes }} 分钟暂无佣金事件。
                  </td>
                </tr>
                <tr
                  v-for="ev in (recent?.events || [])"
                  :key="ev.id"
                  class="border-t border-gray-100 dark:border-dark-700"
                >
                  <td class="px-4 py-2 text-xs text-gray-500">{{ formatTime(ev.created_at) }}</td>
                  <td class="px-4 py-2 font-mono text-xs">#{{ ev.customer_user_id }}</td>
                  <td class="px-4 py-2">{{ formatBpAsDiscount(ev.sale_rate_bp) }}</td>
                  <td class="px-4 py-2 text-right">{{ formatCurrency(ev.charged_amount) }}</td>
                  <td
                    class="px-4 py-2 text-right font-medium"
                    :class="ev.commission < 0 ? 'text-red-500' : 'text-primary-600'"
                  >{{ formatCurrency(ev.commission) }}</td>
                  <td class="px-4 py-2 text-xs">
                    <span :class="eventStatusColor(ev)">{{ eventStatusLabel(ev) }}</span>
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
        </section>

        <!-- 提现入口 -->
        <section class="card">
          <header class="flex flex-wrap items-center justify-between gap-3 border-b border-gray-100 p-5 dark:border-dark-700">
            <div>
              <h2 class="text-base font-semibold text-gray-900 dark:text-white">提现 · 添加客服微信</h2>
              <p class="mt-1 text-xs text-gray-500 dark:text-dark-400">
                客服核验后登记，平台内部审核再处理。联系客服不会创建工单也不占用余额。
              </p>
            </div>
            <button
              class="btn btn-primary"
              type="button"
              @click="openWechatDialog"
            >
              提现 · 加客服微信
            </button>
          </header>
          <div class="p-5 text-sm text-gray-600 dark:text-dark-300">
            <ol class="list-decimal space-y-2 pl-5">
              <li>打开弹窗复制官方客服微信号或扫描二维码。</li>
              <li>发送代理编号 <span class="font-mono text-primary-600 dark:text-primary-400">A-{{ agent.id }}</span> 以及提现意向。</li>
              <li>客服核验后登记，等待平台内部审核结果。</li>
            </ol>
          </div>
        </section>

        <!-- 报价方案 -->
        <section class="card">
          <header class="flex items-center justify-between border-b border-gray-100 p-5 dark:border-dark-700">
            <div>
              <h2 class="text-base font-semibold text-gray-900 dark:text-white">报价方案</h2>
              <p class="mt-1 text-xs text-gray-500 dark:text-dark-400">
                在授权区间 {{ formatBpAsDiscount(agent.allow_min_rate_bp) }} ~ {{ formatBpAsDiscount(agent.allow_max_rate_bp) }} 内自助报价。
              </p>
            </div>
            <button class="btn btn-secondary text-sm" type="button" @click="openCreateOffer">＋ 新建报价</button>
          </header>
          <div class="overflow-x-auto">
            <table class="min-w-full text-sm">
              <thead class="bg-gray-50 text-left text-xs uppercase text-gray-400 dark:bg-dark-800 dark:text-dark-500">
                <tr>
                  <th class="px-4 py-2">方案名</th>
                  <th class="px-4 py-2">成交折扣</th>
                  <th class="px-4 py-2">已使用 / 上限</th>
                  <th class="px-4 py-2">状态</th>
                  <th class="px-4 py-2 text-right">操作</th>
                </tr>
              </thead>
              <tbody>
                <tr v-if="!offers.length">
                  <td colspan="5" class="px-4 py-6 text-center text-gray-400 dark:text-dark-500">还没有报价。新建后会生成专属邀请链接。</td>
                </tr>
                <tr v-for="offer in offers" :key="offer.id" class="border-t border-gray-100 dark:border-dark-700">
                  <td class="px-4 py-3 font-medium text-gray-900 dark:text-white">{{ offer.label }}</td>
                  <td class="px-4 py-3">{{ formatBpAsDiscount(offer.sale_rate_bp) }}</td>
                  <td class="px-4 py-3">
                    {{ offer.used_count }}<span v-if="offer.max_uses"> / {{ offer.max_uses }}</span>
                    <span v-else class="text-gray-400">不限</span>
                  </td>
                  <td class="px-4 py-3">
                    <span
                      :class="offer.status === 'active' ? 'text-primary-600' : 'text-gray-400'"
                    >{{ offer.status === 'active' ? '可邀请' : '已撤销' }}</span>
                  </td>
                  <td class="px-4 py-3 text-right">
                    <button
                      class="btn btn-ghost text-xs"
                      :disabled="offer.status !== 'active'"
                      @click="revokeOffer(offer)"
                    >撤销</button>
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
        </section>

        <AgentCustomerRates :agent="agent" @agent-refreshed="agent = $event" />

        <!-- 日结 -->
        <section class="card">
          <header class="border-b border-gray-100 p-5 dark:border-dark-700">
            <h2 class="text-base font-semibold text-gray-900 dark:text-white">T+1 日结</h2>
            <p class="mt-1 text-xs text-gray-500 dark:text-dark-400">按北京时间次日 10:00 汇总；佣金自动计入可用余额。</p>
          </header>
          <div class="overflow-x-auto">
            <table class="min-w-full text-sm">
              <thead class="bg-gray-50 text-left text-xs uppercase text-gray-400 dark:bg-dark-800 dark:text-dark-500">
                <tr>
                  <th class="px-4 py-2">消费日</th>
                  <th class="px-4 py-2 text-right">合格实扣</th>
                  <th class="px-4 py-2 text-right">净佣金</th>
                  <th class="px-4 py-2 text-right">笔数</th>
                </tr>
              </thead>
              <tbody>
                <tr v-if="!statements.length">
                  <td colspan="4" class="px-4 py-6 text-center text-gray-400 dark:text-dark-500">暂无日结记录。</td>
                </tr>
                <tr v-for="s in statements" :key="s.id" class="border-t border-gray-100 dark:border-dark-700">
                  <td class="px-4 py-3">{{ formatDate(s.service_day) }}</td>
                  <td class="px-4 py-3 text-right">{{ formatCurrency(s.gross_charged) }}</td>
                  <td class="px-4 py-3 text-right font-medium text-primary-600 dark:text-primary-400">{{ formatCurrency(s.net_total) }}</td>
                  <td class="px-4 py-3 text-right">{{ s.event_count }}</td>
                </tr>
              </tbody>
            </table>
          </div>
        </section>
      </template>

      <!-- 微信弹窗 -->
      <div
        v-if="wechatOpen"
        class="fixed inset-0 z-40 flex items-center justify-center bg-black/40 p-4"
        @click.self="wechatOpen = false"
      >
        <div class="w-full max-w-md rounded-lg bg-white p-6 shadow-xl dark:bg-dark-800">
          <h3 class="text-lg font-semibold text-gray-900 dark:text-white">提现 · 添加客服微信</h3>
          <p class="mt-2 text-xs text-gray-500 dark:text-dark-400">
            代理编号 <span class="font-mono text-primary-600 dark:text-primary-400">A-{{ agent?.id }}</span>
            · 可用 <span class="font-semibold text-gray-900 dark:text-white">{{ formatCurrency(wallet?.available || 0) }}</span>
          </p>

          <template v-if="support && (support.handle || support.qr_url)">
            <div
              v-if="isMockSupport"
              class="mt-3 rounded border border-amber-300 bg-amber-50 p-2 text-xs text-amber-700 dark:border-amber-500/40 dark:bg-amber-900/20 dark:text-amber-300"
            >
              当前显示的是占位客服微信（MOCK），仅用于联调与演示。正式上线前请在管理端配置真实客服。
            </div>
            <div v-if="support.qr_url" class="mt-4 flex justify-center">
              <img :src="support.qr_url" alt="客服微信二维码" class="h-40 w-40 rounded border border-gray-100 dark:border-dark-700" />
            </div>
            <div v-if="support.handle" class="mt-4 flex gap-2">
              <input
                readonly
                class="input flex-1"
                :value="support.handle"
              />
              <button type="button" class="btn btn-secondary text-sm" @click="copy(support.handle)">复制</button>
            </div>
            <p v-if="support.note" class="mt-2 text-xs text-gray-500 dark:text-dark-400">{{ support.note }}</p>
          </template>
          <p v-else class="mt-4 text-sm text-amber-600 dark:text-amber-400">
            尚未配置官方客服微信，暂时无法联系。请稍后再试或联系运营。
          </p>

          <div class="mt-4 rounded bg-gray-50 p-3 text-xs text-gray-600 dark:bg-dark-700 dark:text-dark-300">
            请勿通过微信发送密码、验证码、API 密钥或完整银行卡资料。本页不会提交提现单、占用余额或发起付款。
          </div>

          <div class="mt-5 flex justify-end">
            <button type="button" class="btn btn-primary" @click="wechatOpen = false">我知道了</button>
          </div>
        </div>
      </div>

      <!-- 新建报价弹窗 -->
      <div
        v-if="offerFormOpen"
        class="fixed inset-0 z-40 flex items-center justify-center bg-black/40 p-4"
        @click.self="offerFormOpen = false"
      >
        <form class="w-full max-w-md rounded-lg bg-white p-6 shadow-xl dark:bg-dark-800" @submit.prevent="submitOffer">
          <h3 class="text-lg font-semibold text-gray-900 dark:text-white">新建报价方案</h3>
          <p class="mt-2 text-xs text-gray-500 dark:text-dark-400">
            允许范围：{{ formatBpAsDiscount(agent?.allow_min_rate_bp || 0) }} ~ {{ formatBpAsDiscount(agent?.allow_max_rate_bp || 0) }}
          </p>
          <div class="mt-4 space-y-3">
            <label class="block text-sm">
              <span class="font-medium text-gray-700 dark:text-dark-200">方案名称</span>
              <input v-model="offerForm.label" required maxlength="30" class="input mt-1 w-full" placeholder="如：标准客户" />
            </label>
            <label class="block text-sm">
              <span class="font-medium text-gray-700 dark:text-dark-200">成交折扣（折）</span>
              <input
                v-model.number="offerForm.saleRate"
                type="number"
                step="0.01"
                min="0.1"
                max="10"
                required
                class="input mt-1 w-full"
              />
            </label>
            <label class="block text-sm">
              <span class="font-medium text-gray-700 dark:text-dark-200">邀请次数上限（0 不限）</span>
              <input v-model.number="offerForm.maxUses" type="number" min="0" step="1" class="input mt-1 w-full" />
            </label>
            <p v-if="offerError" class="text-sm text-red-500">{{ offerError }}</p>
          </div>
          <div class="mt-5 flex justify-end gap-2">
            <button type="button" class="btn btn-ghost" @click="offerFormOpen = false">取消</button>
            <button type="submit" class="btn btn-primary" :disabled="offerSubmitting">
              {{ offerSubmitting ? '提交中…' : '创建并生成邀请链接' }}
            </button>
          </div>
        </form>
      </div>

      <!-- 新建报价成功：展示链接 -->
      <div
        v-if="newOfferLink"
        class="fixed inset-0 z-40 flex items-center justify-center bg-black/40 p-4"
        @click.self="newOfferLink = ''"
      >
        <div class="w-full max-w-lg rounded-lg bg-white p-6 shadow-xl dark:bg-dark-800">
          <h3 class="text-lg font-semibold text-gray-900 dark:text-white">邀请链接已生成</h3>
          <p class="mt-2 text-xs text-amber-600 dark:text-amber-400">链接只展示一次，请立即复制或分享给客户；离开本页后无法再获取。</p>
          <div class="mt-4 flex gap-2">
            <input readonly class="input flex-1 font-mono text-xs" :value="newOfferLink" />
            <button type="button" class="btn btn-secondary text-sm" @click="copy(newOfferLink)">复制链接</button>
          </div>
          <div v-if="newAffiliateCode" class="mt-3">
            <p class="mb-1 text-xs text-gray-500 dark:text-dark-400">
              旧版邀请返利邀请码（与平台「邀请返利」共用，可单独复制）
            </p>
            <div class="flex gap-2">
              <input readonly class="input flex-1 font-mono" :value="newAffiliateCode" />
              <button type="button" class="btn btn-secondary text-sm" @click="copy(newAffiliateCode)">复制邀请码</button>
            </div>
          </div>
          <div class="mt-5 flex justify-end">
            <button type="button" class="btn btn-primary" @click="newOfferLink = ''">我知道了</button>
          </div>
        </div>
      </div>
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, reactive, ref } from 'vue'
import AppLayout from '@/components/layout/AppLayout.vue'
import AgentCustomerRates from '@/components/agent/AgentCustomerRates.vue'
import {
  agentCommissionAPI,
  formatBpAsDiscount,
  formatCurrency,
  type Agent,
  type AgentOffer,
  type AgentWallet,
  type CommissionEvent,
  type RecentCommissionWindow,
  type Statement,
  type SupportContact
} from '@/api/agentCommission'

const loading = ref(true)
const errorMessage = ref('')
const notAnAgent = ref(false)
const agent = ref<Agent | null>(null)
const wallet = ref<AgentWallet | null>(null)
const offers = ref<AgentOffer[]>([])
const statements = ref<Statement[]>([])
const support = ref<SupportContact | null>(null)
// V1.2 近 N 分钟实时佣金
const recent = ref<RecentCommissionWindow | null>(null)
const recentLoading = ref(false)
const windowMinutes = ref<number>(10)
let recentTimer: number | null = null

const wechatOpen = ref(false)
const isMockSupport = computed(() =>
  Boolean(
    support.value &&
      (support.value.handle === 'usmanta-support-mock' ||
        (support.value.note || '').includes('MOCK'))
  )
)
const offerFormOpen = ref(false)
const offerSubmitting = ref(false)
const offerError = ref('')
const offerForm = reactive({ label: '', saleRate: 3.5, maxUses: 0 })
const newOfferLink = ref('')
const newAffiliateCode = ref('')

onMounted(load)

async function load() {
  loading.value = true
  errorMessage.value = ''
  notAnAgent.value = false
  try {
    agent.value = await agentCommissionAPI.getSelf()
    await Promise.all([
      refreshWallet(),
      refreshOffers(),
      refreshStatements(),
      refreshSupport(),
      refreshRecent()
    ])
    startRecentPolling()
  } catch (err: unknown) {
    // axios 拦截器把错误扁平化为 {status, code, reason, message}，直接读 err.reason；
    // 同时兼容少数路径下 err.response.data.reason 的原始形状，便于手工测试。
    const anyErr = err as {
      reason?: string
      response?: { data?: { reason?: string } }
    }
    const reason = anyErr?.reason || anyErr?.response?.data?.reason || ''
    if (reason === 'AGENT_NOT_FOUND') {
      notAnAgent.value = true
    } else if (reason === 'AGENT_FEATURE_DISABLED') {
      errorMessage.value = '代理佣金功能当前未开启，请联系平台运营。'
    } else {
      errorMessage.value = humanizeError(err, '无法加载代理信息，请稍后再试。')
    }
  } finally {
    loading.value = false
  }
}

async function refreshWallet() {
  try {
    wallet.value = await agentCommissionAPI.getWallet()
  } catch {
    wallet.value = null
  }
}

async function refreshOffers() {
  try {
    offers.value = await agentCommissionAPI.listOffers()
  } catch {
    offers.value = []
  }
}

async function refreshStatements() {
  try {
    const res = await agentCommissionAPI.listStatements({ page: 1, page_size: 10 })
    statements.value = res.items || []
  } catch {
    statements.value = []
  }
}

async function refreshSupport() {
  try {
    support.value = await agentCommissionAPI.getSupportContact()
  } catch {
    support.value = null
  }
}

async function refreshRecent() {
  recentLoading.value = true
  try {
    recent.value = await agentCommissionAPI.recentCommissions({
      minutes: windowMinutes.value,
      limit: 100
    })
  } catch {
    // 静默失败：不影响其他区域
  } finally {
    recentLoading.value = false
  }
}

function startRecentPolling() {
  stopRecentPolling()
  recentTimer = window.setInterval(() => {
    refreshRecent()
  }, 30_000)
}

function stopRecentPolling() {
  if (recentTimer !== null) {
    clearInterval(recentTimer)
    recentTimer = null
  }
}

onUnmounted(() => {
  stopRecentPolling()
})

function eventStatusLabel(ev: CommissionEvent): string {
  if (ev.posted_statement_id) return '已入账'
  if (ev.source_kind === 'reversal') return '冲正'
  switch (ev.eligibility) {
    case 'held':
      return ev.hold_reason ? `挂起 · ${ev.hold_reason}` : '挂起'
    case 'excluded':
      return '不计佣'
    case 'eligible':
    case '':
    default:
      return '待日结'
  }
}

function eventStatusColor(ev: CommissionEvent): string {
  if (ev.posted_statement_id) return 'text-gray-500'
  if (ev.source_kind === 'reversal') return 'text-red-500'
  if (ev.eligibility === 'held') return 'text-amber-500'
  if (ev.eligibility === 'excluded') return 'text-gray-400'
  return 'text-primary-600'
}

function formatTime(input: string): string {
  if (!input) return '—'
  try {
    return new Date(input).toLocaleTimeString('zh-CN', { hour12: false })
  } catch {
    return input
  }
}

function openWechatDialog() {
  wechatOpen.value = true
}

function openCreateOffer() {
  offerForm.label = ''
  offerForm.saleRate = Math.max(3, (agent.value?.default_sale_rate_bp || 3500) / 1000)
  offerForm.maxUses = 0
  offerError.value = ''
  offerFormOpen.value = true
}

async function submitOffer() {
  if (!agent.value) return
  const saleRateBp = Math.round(offerForm.saleRate * 1000)
  if (!offerForm.label.trim()) {
    offerError.value = '请输入方案名称'
    return
  }
  if (saleRateBp < agent.value.allow_min_rate_bp || saleRateBp > agent.value.allow_max_rate_bp) {
    offerError.value = '成交折扣超出授权范围'
    return
  }
  offerSubmitting.value = true
  offerError.value = ''
  try {
    const res = await agentCommissionAPI.createOffer({
      label: offerForm.label.trim(),
      sale_rate_bp: saleRateBp,
      max_uses: offerForm.maxUses || 0
    })
    offerFormOpen.value = false
    const baseUrl = `${window.location.origin}/register`
    newAffiliateCode.value = res.affiliate_code || ''
    const params = new URLSearchParams({ offer: res.token })
    if (newAffiliateCode.value) {
      // 与旧邀请返利共用同一个 aff_code；客户仍可从链接走旧兼容路径。
      params.set('aff', newAffiliateCode.value)
    }
    newOfferLink.value = `${baseUrl}?${params.toString()}`
    await refreshOffers()
  } catch (err: unknown) {
    offerError.value = humanizeError(err, '创建失败，请稍后再试。')
  } finally {
    offerSubmitting.value = false
  }
}

async function revokeOffer(offer: AgentOffer) {
  if (!confirm(`撤销 ${offer.label}？已绑定客户不受影响，但链接将无法再使用。`)) return
  try {
    await agentCommissionAPI.revokeOffer(offer.id)
    await refreshOffers()
  } catch (err: unknown) {
    errorMessage.value = humanizeError(err, '撤销失败。')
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

function humanizeError(err: unknown, fallback: string): string {
  const anyErr = err as { response?: { data?: { message?: string; reason?: string } }; message?: string }
  return anyErr?.response?.data?.message || anyErr?.message || fallback
}

function formatDate(input: string): string {
  if (!input) return '—'
  try {
    return new Date(input).toLocaleDateString('zh-CN')
  } catch {
    return input
  }
}

// Silence unused warning
void computed
</script>
