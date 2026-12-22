import { describe, expect, it } from 'vitest'
import type { ModelPlazaGroup, PlazaModel } from '@/api/modelPlaza'
import {
  entryRate, formatMoney, formatRate, formatTimeWindow, ignoresOfficialTiers, modelDisplayName,
  officialTiers, paidTiers, reasoningMultipliers, replacedRate, requestPrices, sortEntries,
  sortPlatforms, toEntries, withPeriodRows
} from '../plazaPricing'
import { group, interval, model, pricing } from './plazaFixtures'

const entry = (m: PlazaModel = model(), g: Partial<ModelPlazaGroup> = {}) => toEntries([group({ ...g, models: [m] })])[0]

describe('价格与倍率', () => {
  it('实付乘生效倍率,官方价不乘', () => {
    const e = entry(model(), { rate_multiplier: 0.5 })
    expect(paidTiers(e)[0]).toMatchObject({ input: '$1.50', output: '$7.50', cacheRead: '$0.15', cacheWrite: '$1.88' })
    expect(officialTiers(e.model)[0]).toMatchObject({ input: '$3.00', output: '$15.00', cacheWrite1h: '$6.00' })
  })

  it('专属倍率覆盖分组倍率并保留原倍率;相同时不划线', () => {
    const e = entry(model(), { rate_multiplier: 1, user_rate_multiplier: 0.8 })
    expect(entryRate(e)).toBe(0.8)
    expect(replacedRate(e)).toBe(1)
    expect(replacedRate(entry(model(), { rate_multiplier: 1, user_rate_multiplier: 1 }))).toBeNull()
  })

  it('格式化:两位小数、不足一分、空值与折扣百分比', () => {
    expect(formatMoney(0)).toBe('$0.00')
    expect(formatMoney(0.002)).toBe('<$0.01')
    expect(formatMoney(null)).toBe('-')
    expect(formatRate(0.0156)).toBe('1.56%')
    expect(formatRate(0.2)).toBe('20.00%')
    expect(formatRate(1)).toBe('100.00%')
    expect(formatRate(10)).toBe('1000.00%')
    expect(formatRate(0)).toBe('0.00%')
    expect(formatRate(0.00125)).toBe('0.125%')
    expect(formatRate(undefined)).toBe('-')
  })

  it('官方未收录时没有官方档位', () => {
    expect(officialTiers(model({ official_pricing: null }))).toEqual([])
  })

  it('12h 缓存写入价独立展示', () => {
    const e = entry(model({ pricing: pricing({ cache_write_price: null, cache_write_12h_price: 2e-6 }) }))
    expect(paidTiers(e)[0]).toMatchObject({ cacheWrite: null, cacheWrite1h: null, cacheWrite12h: '$2.00' })
  })
})

describe('阶梯', () => {
  it('按下限升序,并生成 ≤上限 / >下限 标签', () => {
    const e = entry(model({
      pricing: pricing({ intervals: [
        interval({ min_tokens: 1_000_000, input_price: 6e-6 }),
        interval({ min_tokens: 200_000, max_tokens: 1_000_000, input_price: 4e-6 }),
        interval({ max_tokens: 200_000, input_price: 3e-6 })
      ] })
    }), { rate_multiplier: 0.5 })
    expect(paidTiers(e).map((x) => [x.label, x.input])).toEqual([['≤200K', '$1.50'], ['≤1M', '$2.00'], ['>1M', '$3.00']])
  })

  it('仅配置区间倍率时由基础价推导', () => {
    const e = entry(model({
      pricing: pricing({
        input_price: 1e-5, output_price: 5e-5, cache_read_price: 2e-6,
        intervals: [interval({ min_tokens: 272_000, input_multiplier: 2, output_multiplier: 1.5, cache_read_multiplier: 2 })]
      })
    }))
    expect(paidTiers(e)[0]).toMatchObject({ label: '>272K', input: '$20.00', output: '$75.00', cacheRead: '$4.00' })
  })

  it('分组关闭阶梯且官方有多档时标记仅按基础档计费;旧后端缺字段不标记', () => {
    const m = model()
    m.official_pricing!.intervals = [interval({ max_tokens: 200_000 }), interval({ min_tokens: 200_000 })]
    expect(ignoresOfficialTiers(entry(m, { long_context_pricing_enabled: false }))).toBe(true)
    expect(ignoresOfficialTiers(entry(m))).toBe(false)
    expect(ignoresOfficialTiers(entry(m, { long_context_pricing_enabled: undefined }))).toBe(false)
    expect(ignoresOfficialTiers(entry(model(), { long_context_pricing_enabled: false }))).toBe(false)
  })
})

describe('按次、按图、按视频', () => {
  it.each([
    { independent: true, rate: 0.5, expected: 0.5, price: '$1.00' },
    { independent: true, rate: 0, expected: 0, price: '$0.00' },
    { independent: true, rate: -1, expected: 0, price: '$0.00' },
    { independent: false, rate: 1, expected: 0.05, price: '$0.10' }
  ])('视频独立倍率 $independent / $rate', ({ independent, rate, expected, price }) => {
    const e = entry(model({ pricing: pricing({ billing_mode: 'video', per_request_price: 2 }) }), {
      rate_multiplier: 0.15, user_rate_multiplier: 0.05,
      image_rate_independent: true, image_rate_multiplier: 9,
      video_rate_independent: independent, video_rate_multiplier: rate
    })
    expect(entryRate(e)).toBe(expected)
    expect(requestPrices(e)).toEqual([{ label: '', price }])
  })

  it('图片按档展示并取图片独立倍率,不把每 token 图片价当按次价', () => {
    const m = model({ pricing: pricing({
      billing_mode: 'image', image_output_price: 3e-5,
      intervals: [interval({ tier_label: '1K', per_request_price: 0.02 }), interval({ tier_label: '2K' })]
    }) })
    expect(requestPrices(entry(m, { rate_multiplier: 0.1, image_rate_independent: true, image_rate_multiplier: 1 })))
      .toEqual([{ label: '1K', price: '$0.02' }])
    m.pricing!.intervals = []
    expect(requestPrices(entry(m))).toEqual([])
  })
})

describe('分时', () => {
  const timed = model({ time_pricing: { timezone: 'Asia/Shanghai', periods: [{ start_time: '00:30', end_time: '08:30:00', multiplier: 0.5 }] } })

  it('时段行紧跟标准行,小倍率不丢精度', () => {
    const [base, night] = withPeriodRows([entry(timed, { rate_multiplier: 0.0156 })])
    expect(base.period).toBeNull()
    expect(entryRate(night)).toBe(0.0078)
    expect(formatTimeWindow(night.period!)).toBe('00:30–08:30')
    expect(night.key).not.toBe(base.key)
  })
})

describe('排序', () => {
  const official = (output: number | null) => ({ input_price: 1e-6, output_price: output, cache_write_price: null, cache_read_price: null })
  const groups = [
    group({ id: 1, rate_multiplier: 0.5, models: [
      model({ name: 'cheap', official_pricing: official(5e-6), pricing: pricing({ output_price: 5e-6 }) }),
      model({ name: 'pricey', official_pricing: official(7.5e-5), pricing: pricing({ output_price: 7.5e-5 }) }),
      model({ name: 'unlisted', official_pricing: null, pricing: null }),
      model({ name: 'image', pricing: pricing({ billing_mode: 'image', per_request_price: 0.01 }) })
    ] }),
    group({ id: 2, rate_multiplier: 0.1, models: [model({ name: 'low-rate', pricing: pricing({ output_price: 2e-5 }) })] })
  ]
  const names = (sort: Parameters<typeof sortEntries>[1]) => sortEntries(toEntries(groups), sort).map((e) => e.model.name)

  it('倍率排序,同倍率按官方价降序,非 token 沉底', () => {
    expect(names('rate-asc')).toEqual(['low-rate', 'pricey', 'cheap', 'unlisted', 'image'])
    expect(names('rate-desc')).toEqual(['pricey', 'cheap', 'unlisted', 'low-rate', 'image'])
  })

  it('价格排序按实付价,无价恒在有价之后', () => {
    expect(names('price-asc')).toEqual(['low-rate', 'cheap', 'pricey', 'unlisted', 'image'])
    expect(names('price-desc')).toEqual(['pricey', 'cheap', 'low-rate', 'unlisted', 'image'])
  })

  it('平台顺序:主力平台在前', () => {
    expect(sortPlatforms(['zhipu', 'gemini', 'deepseek', 'openai', 'anthropic'])).toEqual(['anthropic', 'openai', 'gemini', 'deepseek', 'zhipu'])
  })
})

describe('展示名与思考倍率', () => {
  it.each([
    ['claude-opus-5-1', 'Claude Opus 5.1'],
    ['claude-haiku-4-5-20251001', 'Claude Haiku 4.5 20251001'],
    ['claude-3-5-sonnet', 'Claude 3.5 Sonnet'],
    ['gpt-5.6-sol', 'GPT-5.6 Sol'],
    ['gpt-image-2', 'GPT Image 2'],
    ['gemini-3-pro', 'Gemini 3 Pro'],
    ['provider/Model-v2', 'provider/Model-v2'],
    ['o3-mini', 'o3-mini']
  ])('%s → %s', (id, name) => expect(modelDisplayName(id)).toBe(name))

  it('思考倍率按等级排序并忽略无效值', () => {
    const m = model({ pricing: pricing({ reasoning_effort_multipliers: { max: 3, none: 0.5, high: Infinity, low: 0, unknown: 2 } }) })
    expect(reasoningMultipliers(m)).toEqual([['none', 0.5], ['max', 3]])
  })
})
