import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'

const api = vi.hoisted(() => ({ previewSettlement: vi.fn(), settleOrder: vi.fn() }))
vi.mock('@/api/gateUsdt', () => ({ gateUsdtAPI: api }))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))

import GateUSDTSettleDialog from '../GateUSDTSettleDialog.vue'

const order = {
  trade_no: 'gu_1', amount: 40, pay_amount: '40.012345', network: 'TRON/TRC20' as const, status: 'EXPIRED' as const,
  created_at: '2026-12-22T11:00:00Z', expires_at: '2026-12-22T11:15:00Z',
}
const preview = (manual = false) => ({
  data: { trade_no: 'gu_1', user_id: 7, tx_id: 'ab', pay_amount: '40.012345', paid_amount: '39.500000', credit_amount: '39.500000', paid_at: '2026-12-22T11:20:00Z', outcome: 'UNMATCHED', manual_credit: manual },
})
const open = () => mount(GateUSDTSettleDialog, {
  props: { order },
  global: { stubs: { BaseDialog: { template: '<div><slot /><slot name="footer" /></div>' } } },
})

describe('GateUSDTSettleDialog', () => {
  beforeEach(() => {
    api.previewSettlement.mockReset().mockResolvedValue(preview())
    api.settleOrder.mockReset().mockResolvedValue({ data: {} })
  })

  it('credits only the amount that was checked', async () => {
    const wrapper = open()
    const confirm = wrapper.get('[data-testid="settle-confirm"]')
    expect(confirm.attributes('disabled')).toBeDefined()
    await wrapper.get('input').setValue('ab')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(wrapper.get('[data-testid="settle-preview"]').text()).toContain('39.500000')
    await confirm.trigger('click')
    await flushPromises()
    expect(api.settleOrder).toHaveBeenCalledWith('gu_1', { tx_id: 'ab', credit_amount: '39.500000', confirm_manual_credit: false })
    expect(wrapper.emitted('settled')).toHaveLength(1)
  })

  it('drops the check when the transaction ID changes', async () => {
    const wrapper = open()
    await wrapper.get('input').setValue('ab')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    await wrapper.get('input').setValue('cd')
    expect(wrapper.find('[data-testid="settle-preview"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="settle-confirm"]').attributes('disabled')).toBeDefined()
  })

  it('requires confirmation when balance was already added manually', async () => {
    api.previewSettlement.mockResolvedValue(preview(true))
    const wrapper = open()
    await wrapper.get('input').setValue('ab')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    const confirm = wrapper.get('[data-testid="settle-confirm"]')
    expect(confirm.attributes('disabled')).toBeDefined()
    await wrapper.get('input[type="checkbox"]').setValue(true)
    expect(confirm.attributes('disabled')).toBeUndefined()
  })

  it('shows why a check failed', async () => {
    api.previewSettlement.mockRejectedValue(new Error('not found'))
    const wrapper = open()
    await wrapper.get('input').setValue('ab')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(wrapper.get('[role="alert"]').text()).toContain('not found')
  })
})
