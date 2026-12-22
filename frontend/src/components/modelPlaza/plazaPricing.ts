/**
 * 模型广场的纯计算逻辑:行展开、倍率、价格格式化、排序。
 * 展示口径与后端计费一致:实付 = 渠道单价 × 生效倍率(时段行再乘时段倍率),官方价不乘倍率。
 */
import type { ModelPlazaGroup, PlazaModel, PlazaTimePricingPeriod } from '@/api/modelPlaza'
import type { UserPricingInterval } from '@/api/channels'
import {
  BILLING_MODE_IMAGE,
  BILLING_MODE_TOKEN,
  BILLING_MODE_VIDEO,
  REASONING_EFFORT_LEVELS,
  type BillingMode
} from '@/constants/channel'
import { resolveIntervalPrices } from '@/utils/pricing'
import { platformLabel } from '@/utils/platformColors'

const PER_MILLION = 1_000_000

/** 列表的一行:某分组下的某模型;period 非空时为该模型的分时时段行。 */
export interface PlazaEntry {
  key: string
  group: ModelPlazaGroup
  model: PlazaModel
  period: PlazaTimePricingPeriod | null
}

/** 一档 token 价格,均为格式化后的文本;null 表示该项未配置且无需展示。 */
export interface PlazaPriceTier {
  /** 档位标签,单档时为空串。 */
  label: string
  input: string
  output: string
  cacheRead: string
  cacheWrite: string | null
  cacheWrite1h: string | null
  cacheWrite12h: string | null
}

export type PlazaSort = 'rate-asc' | 'rate-desc' | 'price-asc' | 'price-desc'

// ---------- 倍率 ----------

/** 生效倍率 = 用户专属倍率 ?? 分组默认倍率。 */
export function groupRate(g: ModelPlazaGroup): number {
  return g.user_rate_multiplier ?? g.rate_multiplier
}

export function billingMode(m: PlazaModel): BillingMode {
  return (m.pricing?.billing_mode || BILLING_MODE_TOKEN) as BillingMode
}

export function isTokenBilled(m: PlazaModel): boolean {
  return billingMode(m) === BILLING_MODE_TOKEN
}

/** 图片、视频开启独立倍率时,不取分组/专属倍率。 */
export function usesIndependentRate({ group, model }: PlazaEntry): boolean {
  const mode = billingMode(model)
  return (
    (mode === BILLING_MODE_IMAGE && group.image_rate_independent === true) ||
    (mode === BILLING_MODE_VIDEO && group.video_rate_independent === true)
  )
}

/** 该行实际用于计价的倍率。 */
export function entryRate(entry: PlazaEntry): number {
  const { group, model, period } = entry
  if (usesIndependentRate(entry)) {
    return billingMode(model) === BILLING_MODE_VIDEO
      ? Math.max(0, group.video_rate_multiplier ?? 1)
      : (group.image_rate_multiplier ?? 1)
  }
  const rate = groupRate(group)
  // 只去浮点噪声:倍率可低至 0.0156,不能按 3 位小数取整。
  return period ? Number((rate * period.multiplier).toPrecision(10)) : rate
}

/** 专属倍率与分组默认倍率不同时返回默认倍率(用于划线展示),否则为 null。 */
export function replacedRate(entry: PlazaEntry): number | null {
  const { group, period } = entry
  if (period || usesIndependentRate(entry)) return null
  return groupRate(group) !== group.rate_multiplier ? group.rate_multiplier : null
}

// ---------- 格式化 ----------

/** 固定 2 位小数;大于 0 但不足 $0.01 时显示 <$0.01,避免被误读为免费。 */
export function formatMoney(value: number | null | undefined, scale = 1): string {
  if (value == null) return '-'
  const n = Number((value * scale).toPrecision(10))
  const text = n.toFixed(2)
  return n > 0 && Number(text) === 0 ? '<$0.01' : `$${text}`
}

/** 折扣 = 倍率的百分比(0.18 → 18.00%,即按 18% 计价):至少 2 位小数,更细的保留至 4 位。 */
export function formatRate(rate: number | null | undefined): string {
  if (rate == null || !Number.isFinite(rate)) return '-'
  const [integer, fraction = ''] = (rate * 100).toFixed(4).replace(/0+$/, '').split('.')
  return `${integer}.${fraction.padEnd(2, '0')}%`
}

function trimZero(n: number): string {
  return String(Math.round(n * 100) / 100)
}

function formatTokenCount(n: number): string {
  if (n >= 1_000_000) return `${trimZero(n / 1_000_000)}M`
  if (n >= 1_000) return `${trimZero(n / 1_000)}K`
  return String(n)
}

/** 优先用配置的标签;否则有上限为「≤上限」,末档为「>下限」。 */
export function tierLabel(iv: UserPricingInterval): string {
  if (iv.tier_label) return iv.tier_label
  return iv.max_tokens == null
    ? `>${formatTokenCount(iv.min_tokens)}`
    : `≤${formatTokenCount(iv.max_tokens)}`
}

/** “00:30–08:30”;整分钟的 HH:mm:ss 省略秒。 */
export function formatTimeWindow(p: PlazaTimePricingPeriod): string {
  const clock = (v: string) => v.replace(/^(\d{2}:\d{2}):00$/, '$1')
  return `${clock(p.start_time)}–${clock(p.end_time)}`
}

// ---------- 价格分档 ----------

type TokenPrices = Pick<
  UserPricingInterval,
  | 'input_price'
  | 'output_price'
  | 'cache_read_price'
  | 'cache_write_price'
  | 'cache_write_1h_price'
  | 'cache_write_12h_price'
>

function toTier(prices: TokenPrices | null | undefined, rate: number, label = ''): PlazaPriceTier {
  const price = (v: number | null | undefined) => formatMoney(v == null ? null : v * rate, PER_MILLION)
  const optional = (v: number | null | undefined) => (v == null ? null : price(v))
  return {
    label,
    input: price(prices?.input_price),
    output: price(prices?.output_price),
    cacheRead: price(prices?.cache_read_price),
    cacheWrite: optional(prices?.cache_write_price),
    cacheWrite1h: optional(prices?.cache_write_1h_price),
    cacheWrite12h: optional(prices?.cache_write_12h_price)
  }
}

function sortByContext(intervals: UserPricingInterval[] | undefined): UserPricingInterval[] {
  return [...(intervals ?? [])].sort((a, b) => a.min_tokens - b.min_tokens)
}

function paidIntervals(m: PlazaModel): UserPricingInterval[] {
  return sortByContext(m.pricing?.intervals).map((iv) => resolveIntervalPrices(iv, m.pricing!))
}

/** token 计费的实付价;无阶梯时恰好一档。 */
export function paidTiers(entry: PlazaEntry): PlazaPriceTier[] {
  const rate = entryRate(entry)
  const intervals = paidIntervals(entry.model)
  return intervals.length
    ? intervals.map((iv) => toTier(iv, rate, tierLabel(iv)))
    : [toTier(entry.model.pricing, rate)]
}

/** 官方参考价;官方未收录时为空数组。 */
export function officialTiers(m: PlazaModel): PlazaPriceTier[] {
  if (!m.official_pricing) return []
  const intervals = sortByContext(m.official_pricing.intervals)
  return intervals.length
    ? intervals.map((iv) => toTier(iv, 1, tierLabel(iv)))
    : [toTier(m.official_pricing, 1)]
}

/** 按次/按图/按视频的实付价;label 为空表示单一价。未配置时为空数组。 */
export function requestPrices(entry: PlazaEntry): Array<{ label: string; price: string }> {
  const { pricing } = entry.model
  const rate = entryRate(entry)
  const tiers = (pricing?.intervals ?? []).filter((iv) => iv.per_request_price != null)
  if (tiers.length) {
    return tiers.map((iv) => ({ label: tierLabel(iv), price: formatMoney(iv.per_request_price! * rate) }))
  }
  return pricing?.per_request_price != null
    ? [{ label: '', price: formatMoney(pricing.per_request_price * rate) }]
    : []
}

export function reasoningMultipliers(m: PlazaModel): Array<[string, number]> {
  const multipliers = m.pricing?.reasoning_effort_multipliers
  return REASONING_EFFORT_LEVELS.flatMap((effort) => {
    const v = multipliers?.[effort]
    return typeof v === 'number' && Number.isFinite(v) && v > 0 ? [[effort, v] as [string, number]] : []
  })
}

/** 分组关闭了长上下文阶梯,但该模型官方有阶梯:实付只按基础档计。 */
export function ignoresOfficialTiers({ group, model }: PlazaEntry): boolean {
  return (
    group.long_context_pricing_enabled === false &&
    (model.official_pricing?.intervals?.length ?? 0) > 1
  )
}

// ---------- 行展开与排序 ----------

export function toEntries(groups: ModelPlazaGroup[]): PlazaEntry[] {
  return groups.flatMap((group) =>
    group.models.map((model) => ({
      key: `${group.id}:${model.platform}:${model.name}`,
      group,
      model,
      period: null
    }))
  )
}

/** 标准行之后紧跟该模型的各时段行。排序之后再展开,时段行不会与标准行分离。 */
export function withPeriodRows(entries: PlazaEntry[]): PlazaEntry[] {
  return entries.flatMap((entry) => [
    entry,
    ...(isTokenBilled(entry.model) ? (entry.model.time_pricing?.periods ?? []) : []).map((period, idx) => ({
      ...entry,
      period,
      key: `${entry.key}:${idx}`
    }))
  ])
}

function paidOutput(entry: PlazaEntry): number | null {
  const base = paidIntervals(entry.model)[0]?.output_price ?? entry.model.pricing?.output_price
  return base == null ? null : base * entryRate(entry)
}

/** 空值恒排最后,与升降序无关。 */
function compareNullable(a: number | null, b: number | null, direction: 1 | -1): number {
  if (a == null || b == null) return Number(a == null) - Number(b == null)
  return (a - b) * direction
}

/**
 * token 计费始终在前(按次/按图与 token 价不同量纲);同值按官方输出价从高到低,
 * 再按名称降序,使新版本号在前。
 */
export function sortEntries(entries: PlazaEntry[], sort: PlazaSort): PlazaEntry[] {
  const direction = sort.endsWith('asc') ? 1 : -1
  const value = sort.startsWith('rate') ? entryRate : paidOutput
  return [...entries].sort(
    (a, b) =>
      Number(isTokenBilled(b.model)) - Number(isTokenBilled(a.model)) ||
      compareNullable(value(a), value(b), direction) ||
      compareNullable(
        a.model.official_pricing?.output_price ?? null,
        b.model.official_pricing?.output_price ?? null,
        -1
      ) ||
      b.model.name.localeCompare(a.model.name, undefined, { numeric: true }) ||
      a.group.name.localeCompare(b.group.name)
  )
}

// ---------- 名称 ----------

const FAMILY_NAMES: Record<string, string> = {
  claude: 'Claude',
  gpt: 'GPT',
  gemini: 'Gemini',
  grok: 'Grok',
  deepseek: 'DeepSeek',
  kimi: 'Kimi',
  glm: 'GLM'
}

/**
 * 由模型 ID 生成展示名:claude-opus-5-1 → Claude Opus 5.1,gpt-5.6-sol → GPT-5.6 Sol。
 * 不认识的系列原样返回,避免臆造名称。
 */
export function modelDisplayName(id: string): string {
  const [family, ...rest] = id.split('-')
  const familyName = FAMILY_NAMES[family]
  if (!familyName || rest.length === 0 || rest.some((part) => part === '')) return id

  const words: string[] = []
  for (const part of rest) {
    const previous = words[words.length - 1]
    // 只有 Claude 用连字符分隔主次版本号;8 位日期后缀不参与合并。
    if (family === 'claude' && /^\d{1,2}$/.test(part) && previous && /^\d{1,2}$/.test(previous)) {
      words[words.length - 1] = `${previous}.${part}`
    } else {
      words.push(part.charAt(0).toUpperCase() + part.slice(1))
    }
  }
  const separator = family === 'gpt' && /^\d/.test(words[0]) ? '-' : ' '
  return `${familyName}${separator}${words.join(' ')}`
}

const SERIES_NAMES: Record<string, string> = { anthropic: 'Claude', openai: 'GPT' }

export function platformSeriesName(platform: string): string {
  return SERIES_NAMES[platform] ?? platformLabel(platform)
}

const PLATFORM_ORDER = ['anthropic', 'openai', 'gemini']

/** 主力平台固定在前,其余按字母序。 */
export function sortPlatforms(platforms: string[]): string[] {
  const rank = (p: string) => (PLATFORM_ORDER.includes(p) ? PLATFORM_ORDER.indexOf(p) : PLATFORM_ORDER.length)
  return [...platforms].sort((a, b) => rank(a) - rank(b) || a.localeCompare(b))
}
