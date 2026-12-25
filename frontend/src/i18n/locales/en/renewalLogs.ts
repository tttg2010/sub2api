export default {
  title: 'Automatic Renewal Logs', description: 'Background renewal history and account errors. Refresh data manually.',
  refresh: 'Refresh logs', total: 'Current total accounts', oauth: 'Includes {n} OAuth / Setup Token accounts',
  renewed: 'Accounts renewed in last 24 hours', successTimes: 'Distinct accounts; {n} successful renewals',
  currentErrors: 'Current error accounts', currentErrorsNote: 'All accounts in error state, not failures from the latest cycle',
  failed: 'Accounts with renewal failures in last 24 hours', failedTimes: 'Distinct accounts; {n} failed renewals',
  schedule: 'Checks every {minutes} minutes; renews when less than {hours} hours remain',
  history: 'Logs retained for {days} days; earliest record: {since}. Earlier uncollected history is not reconstructed.',
  observed: 'Data retrieved: {time} · Display timezone: {zone}',
  start: 'Start date', end: 'End date (blank means now)', accountID: 'Account ID',
  filtersNote: 'Dates apply to cycles and details; account ID and result apply to details only. Summary cards show current state and the last 24 hours. Refresh preserves filters and pages and does not trigger renewal.',
  cycles: 'Check cycles', records: '{n} records', checkTime: 'Check time', checked: 'Accounts checked',
  snapshot: '{n} total accounts at this time', unfinished: '{n} records without a final result', details: 'View details', previous: 'Previous', next: 'Next',
  accountDetails: 'Account renewal details', selectedCycle: 'Selected cycle:', allCycles: 'View all cycles', account: 'Account',
  oldExpiry: 'Previous expiry', newExpiry: 'New expiry', reason: 'Reason',
  loadError: 'Could not load data. Check the date range and account ID or retry. Displayed data has not been updated.',
  states: { success: 'Renewed', failed: 'Failed', skipped: 'Skipped', not_due: 'Not due', running: 'Running', interrupted: 'Interrupted / unfinished', completed: 'Completed', incomplete: 'Incomplete logs' },
  reasons: {
    account_on_hold: 'Upstream account on hold', invalid_grant: 'Refresh authorization is invalid (invalid_grant)',
    invalid_client: 'Upstream OAuth client configuration error', invalid_scope: 'Upstream OAuth scope error',
    token_revoked: 'Upstream token revoked', refresh_token_reused: 'Refresh token reuse rejected',
    rate_limit: 'Upstream rate limit', timeout: 'Request timed out', network_error: 'Network connection error', refresh_failed: 'Renewal failed; inspect redacted server logs',
    canceled: 'Task canceled', not_schedulable: 'Account disabled or isolated; automatic renewal skipped', not_supported: 'Not eligible for automatic renewal',
    outside_refresh_window: 'Outside the renewal window or expiry is unknown', state_changed_or_locked: 'State changed, already handled elsewhere, or renewal lock held',
    cycle_stopped_or_provider_paused: 'Cycle stopped or provider safety circuit paused', scan_incomplete: 'Scan incomplete: timeout, restart, or read failure', audit_write_failed: 'Audit write failed; counts may be incomplete'
  }
}
