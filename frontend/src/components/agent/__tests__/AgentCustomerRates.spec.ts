import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { defineComponent } from 'vue'
import AgentCustomerRates from '../AgentCustomerRates.vue'
import type { Agent, CustomerSummary } from '@/api/agentCommission'

const api = vi.hoisted(() => ({ listCustomers: vi.fn(), getSelf: vi.fn(), updateCustomerRate: vi.fn() }))
vi.mock('@/api/agentCommission', () => ({ agentCommissionAPI: api }))

const agent = { id: 1, status: 'active', allow_min_rate_bp: 3000, allow_max_rate_bp: 9000 } as Agent
const customer: CustomerSummary = {
  customer_user_id: 42, masked_email: 'c***@example.com', offer_label: '标准客户',
  bound_at: '2026-12-01T00:00:00Z', sale_rate_bp: 3501, charged_total: 10, commission_total: 1,
  source: 'register', ended_at: null, can_edit_rate: true, customer_rate_managed: true,
  effective_min_rate_bp: 3201, effective_max_rate_bp: 8001
}
const dialogStub = defineComponent({
  props: ['show'],
  template: '<div v-if="show" role="dialog"><slot /></div>'
})
let wrapper: VueWrapper
async function render(rows = [customer]) {
  api.listCustomers.mockResolvedValue({ items: rows, total: rows.length })
  wrapper = mount(AgentCustomerRates, {
    props: { agent }, attachTo: document.body,
    global: { stubs: { BaseDialog: dialogStub } }
  })
  await flushPromises()
  return wrapper
}
async function open() {
  await wrapper.get('button[aria-label^="调整客户"]').trigger('click')
}
async function submit(value: string) {
  await wrapper.get('input').setValue(value)
  await wrapper.get('form').trigger('submit')
  await flushPromises()
}

beforeEach(() => {
  vi.resetAllMocks()
  api.getSelf.mockResolvedValue(agent)
  api.updateCustomerRate.mockResolvedValue({ customer_user_id: 42, sale_rate_bp: 4001 })
})
afterEach(() => { wrapper?.unmount() })

describe('AgentCustomerRates', () => {
  it('requires explicit activation confirmation and permits the same legacy rate', async () => {
    await render([{ ...customer, customer_rate_managed: false }])
    await open()
    await submit('3.501')
    expect(api.updateCustomerRate).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('请先勾选确认')
    expect(wrapper.text()).toContain('订阅消费')
    expect(wrapper.text()).toContain('缓存存储')
    await wrapper.get('input[type="checkbox"]').setValue(true)
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(api.updateCustomerRate).toHaveBeenCalledWith(42, { sale_rate_bp: 3501, expected_sale_rate_bp: 3501 })
  })
  it('rejects unchanged values for already managed customers', async () => {
    await render()
    await open()
    await submit('3.501')
    expect(api.updateCustomerRate).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('新折扣与当前折扣相同')
  })
  it('shows exact current rate, effective and authorized bounds with future-only explanation', async () => {
    await render()
    await open()
    expect(wrapper.get('input').element.value).toBe('3.501')
    expect(wrapper.text()).toContain('3.201 折 ~ 8.001 折')
    expect(wrapper.text()).toContain('3 折 ~ 9 折')
    expect(wrapper.text()).toContain('历史用量')
    expect(wrapper.text()).toContain('按请求开始时的折扣计算')
    expect(wrapper.text()).toContain('修改后新请求生效，进行中的请求沿用已确定折扣')
    expect(wrapper.text()).not.toContain('开始计费时')
    expect(wrapper.text()).toContain('简易模式与启用 OpenAI Free Fast 的分组不适用此折扣')
    expect(wrapper.get('label').attributes('for')).toBe('customer-rate-input')
  })
  it.each([
    { ended_at: '2026-12-02' }, { source: 'manual' }, { can_edit_rate: false },
    { effective_min_rate_bp: 9000 }, { effective_min_rate_bp: undefined }
  ])('does not expose actions for an ineligible binding %j', async overrides => {
    await render([{ ...customer, ...overrides } as CustomerSummary])
    expect(wrapper.find('button[aria-label^="调整客户"]').exists()).toBe(false)
  })
  it('hides adjustment for an inactive agent', async () => {
    await render()
    await wrapper.setProps({ agent: { ...agent, status: 'paused' } })
    expect(wrapper.find('button[aria-label^="调整客户"]').exists()).toBe(false)
  })
  it.each(['3.200', '8.002', '3.5011', '3e0'])('rejects invalid or out-of-range %s', async value => {
    await render()
    await open()
    await submit(value)
    expect(api.updateCustomerRate).not.toHaveBeenCalled()
    expect(wrapper.get('input').attributes('aria-invalid')).toBe('true')
    expect(document.activeElement).toBe(wrapper.get('input').element)
  })
  it.each(['3.201', '8.001'])('accepts exact inclusive endpoint %s', async value => {
    await render()
    await open()
    await submit(value)
    expect(api.updateCustomerRate).toHaveBeenCalledWith(42, {
      sale_rate_bp: value === '3.201' ? 3201 : 8001, expected_sale_rate_bp: 3501
    })
    expect(wrapper.find('[role="dialog"]').exists()).toBe(false)
    expect(wrapper.get('[role="status"]').text()).toContain('已更新')
    expect(api.listCustomers).toHaveBeenCalledTimes(2)
  })
  it('prevents duplicate requests and dismissal while saving', async () => {
    await render()
    await open()
    let resolve!: (value: unknown) => void
    api.updateCustomerRate.mockImplementation(() => new Promise(done => { resolve = done }))
    await wrapper.get('input').setValue('4.001')
    await wrapper.get('form').trigger('submit')
    await wrapper.get('form').trigger('submit')
    expect(api.updateCustomerRate).toHaveBeenCalledTimes(1)
    expect(wrapper.get('button[type="submit"]').attributes('disabled')).toBeDefined()
    expect(wrapper.get('form').attributes('aria-busy')).toBe('true')
    resolve({ customer_user_id: 42, sale_rate_bp: 4001 })
    await flushPromises()
  })
  it('preserves input and exposes retry after a generic server error', async () => {
    await render()
    await open()
    api.updateCustomerRate.mockRejectedValueOnce({ status: 500 })
    await submit('4.001')
    expect(wrapper.get('input').element.value).toBe('4.001')
    expect(wrapper.text()).toContain('保存失败')
    expect(wrapper.get('button[type="submit"]').attributes('disabled')).toBeUndefined()
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(api.updateCustomerRate).toHaveBeenCalledTimes(2)
  })
  it('refreshes stale rate and requires explicit resubmit with fresh expected value', async () => {
    await render()
    await open()
    api.updateCustomerRate.mockRejectedValueOnce({ reason: 'AGENT_RATE_CONFLICT' })
    api.listCustomers.mockResolvedValue({ items: [{ ...customer, sale_rate_bp: 3701 }], total: 1 })
    await submit('4.001')
    expect(wrapper.text()).toContain('3.701 折')
    expect(wrapper.text()).toContain('请核对新折扣后再次保存')
    expect(api.updateCustomerRate).toHaveBeenCalledTimes(1)
    expect(api.getSelf).toHaveBeenCalledTimes(1)
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(api.updateCustomerRate).toHaveBeenLastCalledWith(42, { sale_rate_bp: 4001, expected_sale_rate_bp: 3701 })
  })
  it('blocks stale submission when refresh fails and offers refresh retry', async () => {
    await render()
    await open()
    api.updateCustomerRate.mockRejectedValueOnce({ reason: 'AGENT_RATE_CONFLICT' })
    api.getSelf.mockRejectedValueOnce(new Error('offline'))
    await submit('4.001')
    expect(wrapper.text()).toContain('为避免覆盖其他修改')
    expect(wrapper.get('button[type="submit"]').attributes('disabled')).toBeDefined()
    await wrapper.get('form').trigger('submit')
    expect(api.updateCustomerRate).toHaveBeenCalledTimes(1)
    const retry = wrapper.findAll('button').find(button => button.text() === '刷新客户信息')!
    await retry.trigger('click')
    await flushPromises()
    expect(wrapper.get('button[type="submit"]').attributes('disabled')).toBeUndefined()
  })
  it('does not retry when binding becomes inactive', async () => {
    await render()
    await open()
    api.updateCustomerRate.mockRejectedValueOnce({ reason: 'AGENT_CUSTOMER_NOT_EDITABLE' })
    api.listCustomers.mockResolvedValue({ items: [{ ...customer, can_edit_rate: false }], total: 1 })
    await submit('4.001')
    expect(wrapper.text()).toContain('该客户当前不可调整折扣')
    expect(wrapper.get('button[type="submit"]').attributes('disabled')).toBeDefined()
  })
  it('revalidates against newly restricted bounds before allowing another write', async () => {
    await render()
    await open()
    api.updateCustomerRate.mockRejectedValueOnce({ response: { data: { reason: 'AGENT_RATE_OUT_OF_RANGE' } } })
    api.listCustomers.mockResolvedValue({ items: [{ ...customer, effective_min_rate_bp: 4501 }], total: 1 })
    await submit('4.001')
    expect(wrapper.text()).toContain('4.501 折 ~ 8.001 折')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(api.updateCustomerRate).toHaveBeenCalledTimes(1)
    expect(wrapper.text()).toContain('新折扣必须在')
  })
  it('keeps page parameters when refreshing after an update', async () => {
    await render()
    api.listCustomers.mockResolvedValue({ items: [customer], total: 11 })
    await wrapper.findAll('button').find(button => button.text() === '刷新客户')!.trigger('click')
    await flushPromises()
    await wrapper.findAll('button').find(button => button.text() === '下一页')!.trigger('click')
    await flushPromises()
    expect(api.listCustomers).toHaveBeenLastCalledWith({ page: 2, page_size: 10 })
    await open()
    await submit('4.001')
    expect(api.listCustomers).toHaveBeenLastCalledWith({ page: 2, page_size: 10 })
  })
  it('shows failed loading rather than an empty customer list, with retry', async () => {
    await render()
    api.listCustomers.mockRejectedValueOnce(new Error('offline'))
    await wrapper.findAll('button').find(button => button.text() === '刷新客户')!.trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain('客户列表加载失败')
    expect(wrapper.get('button[aria-label^="调整客户"]').attributes('aria-disabled')).toBe('true')
  })
  it('traps keyboard focus within the editor', async () => {
    await render()
    await open()
    const input = wrapper.get('input')
    const submitButton = wrapper.get('button[type="submit"]')
    input.element.focus()
    await input.trigger('keydown', { key: 'Tab', shiftKey: true })
    expect(document.activeElement).toBe(submitButton.element)
    submitButton.element.focus()
    await submitButton.trigger('keydown', { key: 'Tab' })
    expect(document.activeElement).toBe(input.element)
  })
  it('uses the shared dialog label, initial focus, Escape and trigger restoration', async () => {
    api.listCustomers.mockResolvedValue({ items: [customer], total: 1 })
    wrapper = mount(AgentCustomerRates, { props: { agent }, attachTo: document.body })
    await flushPromises()
    const trigger = wrapper.get('button[aria-label^="调整客户"]')
    trigger.element.focus()
    await trigger.trigger('click')
    await flushPromises()
    const dialog = document.querySelector('[role="dialog"]')!
    expect(dialog.getAttribute('aria-modal')).toBe('true')
    expect(document.getElementById(dialog.getAttribute('aria-labelledby')!)?.textContent).toBe('调整客户折扣')
    expect(document.activeElement?.id).toBe('customer-rate-input')
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
    await flushPromises()
    expect(document.activeElement).toBe(trigger.element)
  })
})
