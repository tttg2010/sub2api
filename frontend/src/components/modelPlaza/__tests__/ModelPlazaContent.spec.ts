import { beforeEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import ModelPlazaContent from '../ModelPlazaContent.vue'
import PlazaModelRow from '../PlazaModelRow.vue'
import Select from '@/components/common/Select.vue'
import type { ModelPlazaGroup } from '@/api/modelPlaza'
import { group, interval, model, pricing } from './plazaFixtures'

const { copyToClipboard } = vi.hoisted(() => ({ copyToClipboard: vi.fn().mockResolvedValue(true) }))
vi.mock('@/composables/useClipboard', () => ({ useClipboard: () => ({ copyToClipboard }) }))
vi.mock('vue-i18n', async () => ({
  ...(await vi.importActual<typeof import('vue-i18n')>('vue-i18n')),
  useI18n: () => ({ t: (key: string) => key })
}))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ cachedPublicSettings: null }) }))
vi.mock('@/stores/auth', () => ({ useAuthStore: () => ({ isAuthenticated: true }) }))

const claude = group({ id: 1, name: 'Claude', rate_multiplier: 0.2 })
const gpt = group({ id: 2, name: 'GPT', platform: 'openai', rate_multiplier: 0.1, models: [model({ name: 'gpt-5.6-sol', platform: 'openai' })] })
const mixed = group({ id: 3, name: 'Mixed', platform: 'composite', rate_multiplier: 0.3, models: [
  model({ name: 'claude-opus-5-1' }), model({ name: 'gemini-3-pro', platform: 'gemini' })
] })

function mountPlaza(groups: ModelPlazaGroup[] = [claude, gpt, mixed]) {
  return mount(ModelPlazaContent, { props: { response: { description: '', groups }, loading: false } })
}
type Wrapper = ReturnType<typeof mountPlaza>
const ids = (w: Wrapper) => w.findAllComponents(PlazaModelRow).map((r) => r.get('code').text())
const platformButton = (w: Wrapper, label: string) => w.findAll('button[aria-pressed]').find((b) => b.text() === label)!

describe('ModelPlazaContent', () => {
  beforeEach(() => copyToClipboard.mockClear())

  it('默认按倍率升序平铺全部分组', () => {
    expect(ids(mountPlaza())).toEqual(['gpt-5.6-sol', 'claude-sonnet-4-6', 'gemini-3-pro', 'claude-opus-5-1'])
  })

  it('平台筛选按模型平台归类,并切换页头', async () => {
    const w = mountPlaza()
    expect(w.get('h1').text()).toBe('modelPlaza.allModels')
    await platformButton(w, 'Anthropic').trigger('click')
    expect(ids(w)).toEqual(['claude-sonnet-4-6', 'claude-opus-5-1'])
    expect(w.get('h1').text()).toBe('modelPlaza.seriesTitle')
    expect(platformButton(w, 'Anthropic').attributes('aria-pressed')).toBe('true')
  })

  it('切换平台时重置不适用的分组', async () => {
    const w = mountPlaza()
    w.findAllComponents(Select)[0].vm.$emit('update:modelValue', 2)
    await w.vm.$nextTick()
    expect(ids(w)).toEqual(['gpt-5.6-sol'])
    await platformButton(w, 'Anthropic').trigger('click')
    expect(ids(w)).toEqual(['claude-sonnet-4-6', 'claude-opus-5-1'])
  })

  it('可按 ID 或展示名搜索,无结果时提示', async () => {
    const w = mountPlaza()
    const input = w.get('input[type="text"]')
    await input.setValue('opus 5.1')
    expect(ids(w)).toEqual(['claude-opus-5-1'])
    await input.setValue('GPT-5.6-SOL')
    expect(ids(w)).toEqual(['gpt-5.6-sol'])
    await input.setValue('nothing')
    expect(w.text()).toContain('modelPlaza.noSearchResult')
  })

  it('排序下拉改变顺序', async () => {
    const w = mountPlaza()
    w.findAllComponents(Select).at(-1)!.vm.$emit('update:modelValue', 'rate-desc')
    await w.vm.$nextTick()
    expect(ids(w)[0]).toBe('gemini-3-pro')
    expect(ids(w).at(-1)).toBe('gpt-5.6-sol')
  })

  it('复制按钮复制原始模型 ID', async () => {
    const w = mountPlaza([group({ models: [model({ name: 'provider/Model-v2' })] })])
    await w.get('button[aria-label="modelPlaza.table.copyModelId"]').trigger('click')
    expect(copyToClipboard).toHaveBeenCalledWith('provider/Model-v2')
  })

  it('专属倍率划线展示原倍率', () => {
    const w = mountPlaza([group({ user_rate_multiplier: 0.8 })])
    expect(w.get('[data-rate="original"]').text()).toBe('100.00%')
    expect(w.get('[data-rate="effective"]').text()).toBe('80.00%')
  })

  it('官方价只在有折扣时划线', () => {
    const struck = (rate: number) => mountPlaza([group({ rate_multiplier: rate })]).get('[data-official="input"]').classes('line-through')
    expect(struck(0.5)).toBe(true)
    expect(struck(1)).toBe(false)
    expect(struck(1.2)).toBe(false)
  })

  it('缓存读写价分别标明', () => {
    const paid = mountPlaza([group()]).get('[data-section="paid"]')
    expect(paid.get('[data-price="cache"]').text()).toBe('$0.30')
    expect(paid.get('[data-price="cache-write"]').text()).toContain('$3.75')
  })

  it('官方价按档配对列在现价下方;档位不一致时单独标注档位', () => {
    const tiers = [interval({ max_tokens: 200_000, input_price: 3e-6 }), interval({ min_tokens: 200_000, input_price: 6e-6 })]
    const m = model({ pricing: pricing({ intervals: tiers }) })
    m.official_pricing!.intervals = tiers
    const order = (w: Wrapper) => w.findAll('[data-price="input"], [data-official="input"]').map((e) => e.text())
    expect(order(mountPlaza([group({ rate_multiplier: 0.5, models: [m] })]))).toEqual(['$1.50', '$3.00', '$3.00', '$6.00'])

    const baseOnly = mountPlaza([group({ rate_multiplier: 0.5, long_context_pricing_enabled: false, models: [{ ...m, pricing: pricing() }] })])
    expect(order(baseOnly)).toEqual(['$1.50', '$3.00', '$6.00'])
    expect(baseOnly.get('[data-section="paid"]').text()).toContain('>200K')
  })

  it('官方未收录时不显示官方价;按图计费的官方价仅作参考', () => {
    expect(mountPlaza([group({ models: [model({ official_pricing: null })] })]).find('[data-official]').exists()).toBe(false)
    const image = mountPlaza([group({ rate_multiplier: 0.5, models: [model({ pricing: pricing({ billing_mode: 'image', per_request_price: 0.2 }) })] })])
    expect(image.get('[data-official="reference"]').text()).toContain('$15.00')
    expect(image.find('.line-through').exists()).toBe(false)
  })

  it('分时行与高峰说明', () => {
    const w = mountPlaza([group({
      subscription_type: 'subscription', peak_rate_enabled: true, peak_start: '14:00', peak_end: '18:00', peak_rate_multiplier: 1.5,
      models: [model({ time_pricing: { timezone: 'Asia/Shanghai', weekdays_only: true, periods: [{ start_time: '00:30', end_time: '08:30', multiplier: 0.5 }] } })]
    })])
    expect(w.findAllComponents(PlazaModelRow)).toHaveLength(2)
    const tag = w.get('[data-tag="period"]')
    expect(tag.text()).toContain('00:30–08:30')
    expect(tag.attributes('title')).toBe('modelPlaza.table.timePricingRowHintWeekdaysmodelPlaza.table.timePricingRowHintPeak')
    expect(w.find('[data-tag="peak"]').exists()).toBe(true)
  })

  it('按图计费显示单位;未配置定价时给出说明', () => {
    const image = mountPlaza([group({ models: [model({ pricing: pricing({ billing_mode: 'image', per_request_price: 0.2 }) })] })])
    expect(image.get('[data-section="paid"]').text()).toContain('$0.20modelPlaza.table.perUnitImage')
    const none = mountPlaza([group({ models: [model({ pricing: pricing({ billing_mode: 'image' }) })] })])
    expect(none.text()).toContain('modelPlaza.detail.noPricing')
  })

  it('加载、失败、空数据', async () => {
    const w = mountPlaza([])
    expect(w.text()).toContain('modelPlaza.empty')
    await w.setProps({ error: true })
    expect(w.find('[role="alert"]').exists()).toBe(true)
    await w.setProps({ loading: true })
    expect(w.find('[role="status"]').exists()).toBe(true)
  })
})
