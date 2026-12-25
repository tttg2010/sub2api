import { beforeEach, afterEach, describe, expect, it, vi } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import RenewalLogsView from '../RenewalLogsView.vue'
import { renewalLogs } from '@/api/admin/renewalLogs'

vi.mock('@/api/admin/renewalLogs', () => ({ renewalLogs: { summary: vi.fn(), cycles: vi.fn(), entries: vi.fn() } }))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key, te: () => true }) }))
vi.mock('@/components/layout/AppLayout.vue', () => ({ default: { template: '<div><slot /></div>' } }))

describe('renewal log queries', () => {
  beforeEach(() => {
    vi.useFakeTimers(); vi.setSystemTime(new Date('2026-12-25T09:00:00Z'))
    vi.mocked(renewalLogs.summary).mockResolvedValue({ enabled: true, check_interval_minutes: 60, refresh_before_expiry_hours: 1, retention_days: 90, summary: { observed_at: '2026-12-25T09:00:00Z', total_accounts: 300, oauth_accounts: 200, error_accounts: 5, success_24h: 110, renewed_accounts_24h: 110, failed_24h: 5, failed_accounts_24h: 5, history_since: null } })
    vi.mocked(renewalLogs.cycles).mockResolvedValue({ items: [], total: 0, page: 1, page_size: 20 })
    vi.mocked(renewalLogs.entries).mockResolvedValue({ items: [], total: 0, page: 1, page_size: 50 })
  })
  afterEach(() => { vi.useRealTimers(); vi.clearAllMocks() })
  it('only refreshes on demand and preserves filters while advancing a blank end date', async () => {
    const view = mount(RenewalLogsView); await flushPromises()
    await view.get('[data-testid="account"]').setValue('25')
    await view.get('[data-testid="status"]').setValue('failed')
    await view.get('[data-testid="start"]').setValue('2026-12-24T12:00')
    await view.get('form').trigger('submit'); await flushPromises()
    const before = vi.mocked(renewalLogs.entries).mock.calls.at(-1)![0]
    expect(before.account_id).toBe(25); expect(before.status).toBe('failed')
    const calls = vi.mocked(renewalLogs.entries).mock.calls.length
    vi.advanceTimersByTime(3600000); await flushPromises()
    expect(renewalLogs.entries).toHaveBeenCalledTimes(calls)
    await view.get('[data-testid="refresh"]').trigger('click'); await flushPromises()
    const after = vi.mocked(renewalLogs.entries).mock.calls.at(-1)![0]
    expect(after).toMatchObject({ account_id: 25, status: 'failed', start_time: before.start_time, page: before.page })
    expect(Date.parse(after.end_time!)).toBeGreaterThan(Date.parse(before.end_time!))
    view.unmount()
  })
  it('shows failures without replacing previously loaded data', async () => {
    const view = mount(RenewalLogsView); await flushPromises()
    vi.mocked(renewalLogs.entries).mockRejectedValueOnce(new Error('unavailable'))
    await view.get('[data-testid="refresh"]').trigger('click'); await flushPromises()
    expect(view.get('[role="alert"]').text()).toContain('renewalLogs.loadError')
    expect(view.text()).toContain('300'); view.unmount()
  })
})
