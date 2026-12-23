import { describe, expect, it, vi } from 'vitest'
import { agentCommissionAPI } from '../agentCommission'

const { patch } = vi.hoisted(() => ({ patch: vi.fn() }))
vi.mock('../client', () => ({ apiClient: { patch } }))

describe('agent customer rate API contract', () => {
  it('sends integer rate and expected snapshot only to the scoped endpoint', async () => {
    const data = { customer_user_id: 42, sale_rate_bp: 3501, previous_sale_rate_bp: 4000, customer_rate_managed: true, effective_min_rate_bp: 3000, effective_max_rate_bp: 9000 }
    patch.mockResolvedValueOnce({ data })
    expect(await agentCommissionAPI.updateCustomerRate(42, { sale_rate_bp: 3501, expected_sale_rate_bp: 4000 })).toEqual(data)
    expect(patch).toHaveBeenCalledWith('/agent-commission/customers/42/rate', { sale_rate_bp: 3501, expected_sale_rate_bp: 4000 })
  })
})
