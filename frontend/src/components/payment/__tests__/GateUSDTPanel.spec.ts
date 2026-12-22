import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import QRCode from 'qrcode'

const gateApi = vi.hoisted(() => ({
  createOrder: vi.fn(),
  getOrder: vi.fn(),
  getMyOrders: vi.fn(),
}))

vi.mock('@/api/gateUsdt', () => ({ gateUsdtAPI: gateApi }))
vi.mock('qrcode', () => ({ default: { toCanvas: vi.fn().mockResolvedValue(undefined) } }))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))

import GateUSDTPanel from '../GateUSDTPanel.vue'

const pendingOrder = (overrides: Record<string, unknown> = {}) => ({
  trade_no: 'gate_123456',
  amount: 10,
  pay_amount: '10.012345',
  network: 'TRON/TRC20',
  address: 'TExampleAddress',
  status: 'PENDING',
  created_at: '2026-12-20T11:00:00Z',
  expires_at: '2099-12-20T11:15:00Z',
  ...overrides,
})

describe('GateUSDTPanel', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    vi.clearAllMocks()
    gateApi.createOrder.mockReset()
    gateApi.getOrder.mockReset()
    gateApi.getMyOrders.mockReset().mockResolvedValue({ data: { items: [], total: 0 } })
  })

  afterEach(() => vi.useRealTimers())

  it('rejects decimal input instead of silently truncating it', async () => {
    const wrapper = mount(GateUSDTPanel, { props: { enabled: true } })
    await flushPromises()

    const input = wrapper.get('#gate-usdt-amount')
    await input.setValue('10.5')
    expect(wrapper.text()).toContain('payment.gateUsdt.amountInvalidInteger')
    expect(wrapper.get('button.btn-primary').attributes('disabled')).toBeDefined()
    expect(gateApi.createOrder).not.toHaveBeenCalled()
    wrapper.unmount()
  })

  it('only generates a QR for the server-supplied address and removes it on expiry', async () => {
    gateApi.createOrder.mockResolvedValue({ data: pendingOrder({ expires_at: new Date(Date.now() + 1500).toISOString() }) })
    const wrapper = mount(GateUSDTPanel, { props: { enabled: true } })
    await flushPromises()
    expect(gateApi.createOrder).not.toHaveBeenCalled()
    await wrapper.get('#gate-usdt-amount').setValue('10')
    await wrapper.get('button.btn-primary').trigger('click')
    await flushPromises()
    expect(gateApi.createOrder).toHaveBeenCalledWith(10)
    expect(QRCode.toCanvas).toHaveBeenCalledWith(wrapper.get('canvas').element, 'TExampleAddress', expect.any(Object))
    expect(wrapper.text()).toContain('10.012345')
    await vi.advanceTimersByTimeAsync(2000)
    expect(wrapper.find('canvas').exists()).toBe(false)
    expect(wrapper.text()).not.toContain('TExampleAddress')
    expect(wrapper.text()).toContain('payment.gateUsdt.expiredTitle')
    wrapper.unmount()
  })

  it.each([{ network: 'ETH' }, { pay_amount: '10.01' }, { status: 'REVIEW' }, { expires_at: 'invalid' }])('suppresses unsafe recovered instructions: %o', async (fields) => {
    gateApi.getMyOrders.mockResolvedValue({ data: { items: [pendingOrder()] } })
    gateApi.getOrder.mockResolvedValue({ data: pendingOrder(fields) })
    const wrapper = mount(GateUSDTPanel, { props: { enabled: true } })
    await flushPromises()
    expect(wrapper.find('canvas').exists()).toBe(false)
    expect(wrapper.text()).not.toContain('TExampleAddress')
    expect(QRCode.toCanvas).not.toHaveBeenCalled()
    wrapper.unmount()
  })

  it('hides payment instructions and leaves one refresh action when address is unavailable', async () => {
    gateApi.getMyOrders.mockResolvedValue({ data: { items: [pendingOrder({ address: undefined })], total: 1 } })
    gateApi.getOrder.mockResolvedValue({ data: pendingOrder({ address: undefined }) })
    const wrapper = mount(GateUSDTPanel, { props: { enabled: true } })
    await flushPromises()

    expect(wrapper.text()).toContain('payment.gateUsdt.addressPendingTitle')
    expect(wrapper.text()).not.toContain('payment.gateUsdt.instructionsTitle')
    expect(wrapper.findAll('button').filter(button => button.text() === 'common.refresh')).toHaveLength(1)
    wrapper.unmount()
  })

  it.each([['iPhone', true], ['Windows NT 10.0', false]])('offers imToken only on mobile: %s', async (agent, visible) => {
    const spy = vi.spyOn(navigator, 'userAgent', 'get').mockReturnValue(`Mozilla/5.0 (${agent})`)
    gateApi.getMyOrders.mockResolvedValue({ data: { items: [pendingOrder()] } })
    gateApi.getOrder.mockResolvedValue({ data: pendingOrder() })
    const wrapper = mount(GateUSDTPanel, { props: { enabled: true } })
    await flushPromises()
    const entry = wrapper.find('[data-testid="imtoken-entry"] a')
    expect(entry.exists()).toBe(visible)
    if (visible) expect(entry.attributes('href')).toBe('imtokenv2://navigate/AssetsTab')
    wrapper.unmount()
    spy.mockRestore()
  })

  it('refreshes an active order and clears a transient polling error after recovery', async () => {
    gateApi.getMyOrders.mockResolvedValue({ data: { items: [pendingOrder()], total: 1 } })
    gateApi.getOrder.mockResolvedValueOnce({ data: pendingOrder() })
      .mockRejectedValueOnce(new Error('temporary'))
      .mockResolvedValue({ data: pendingOrder({ status: 'COMPLETED', paid_at: '2026-12-20T11:05:00Z', tx_id: 'tx-1' }) })
    const wrapper = mount(GateUSDTPanel, { props: { enabled: true } })
    await flushPromises()
    expect(QRCode.toCanvas).toHaveBeenCalledTimes(1)
    await vi.advanceTimersByTimeAsync(5000)
    await flushPromises()
    expect(wrapper.text()).toContain('temporary')

    await vi.advanceTimersByTimeAsync(5000)
    await flushPromises()
    expect(wrapper.text()).not.toContain('temporary')
    expect(wrapper.text()).toContain('payment.gateUsdt.completedTitle')
    expect(wrapper.emitted('completed')).toHaveLength(1)
    expect(wrapper.find('canvas').exists()).toBe(false)
    wrapper.unmount()
  })
})
