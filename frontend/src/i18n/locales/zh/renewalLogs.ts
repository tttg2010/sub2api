export default {
  title: '自动续期日志', description: '查看后台自动续期记录与账号异常，手动刷新数据。',
  refresh: '刷新日志', total: '当前账号总数', oauth: '其中 OAuth / Setup Token 账号 {n} 个',
  renewed: '近 24 小时自动续期账号', successTimes: '去重账号数，成功续期共 {n} 次',
  currentErrors: '当前异常账号', currentErrorsNote: '全站状态为错误的账号，不等于本轮续期失败数',
  failed: '近 24 小时续期失败账号', failedTimes: '去重账号数，失败共 {n} 次',
  schedule: '后台每 {minutes} 分钟检查一次，到期不足 {hours} 小时自动续期',
  history: '日志保留 {days} 天；可查询记录起始时间：{since}。历史未采集记录不补算。',
  observed: '数据读取时间：{time} · 时间显示时区：{zone}',
  start: '开始日期', end: '结束日期（留空为至今）', accountID: '账号 ID',
  filtersNote: '日期筛选作用于轮次和账号明细；账号 ID 与结果筛选仅作用于明细。顶部统计固定为当前状态及近 24 小时。刷新保留条件与页码，不触发续期。',
  cycles: '每轮检查记录', records: '共 {n} 条', checkTime: '检查时间', checked: '本轮检查数',
  snapshot: '当时全站 {n} 个账号', unfinished: '{n} 条尚无最终结果', details: '查看明细', previous: '上一页', next: '下一页',
  accountDetails: '账号续期明细', selectedCycle: '当前轮次：', allCycles: '查看全部轮次', account: '账号',
  oldExpiry: '续期前到期时间', newExpiry: '续期后到期时间', reason: '原因',
  loadError: '读取失败，请检查日期、账号 ID 或稍后重试；当前显示的数据未更新。',
  states: { success: '续期成功', failed: '续期失败', skipped: '跳过', not_due: '无需续期', running: '执行中', interrupted: '中断 / 未完成', completed: '检查完成', incomplete: '日志不完整' },
  reasons: {
    account_on_hold: '上游账号受限（account_on_hold）', invalid_grant: '刷新授权失效（invalid_grant）',
    invalid_client: '上游 OAuth 客户端配置异常', invalid_scope: '上游 OAuth 权限范围异常',
    token_revoked: '上游令牌已撤销', refresh_token_reused: '上游拒绝重复使用刷新令牌',
    rate_limit: '上游限流', timeout: '请求超时', network_error: '网络连接异常', refresh_failed: '续期失败，需检查服务器脱敏日志',
    canceled: '任务已取消', not_schedulable: '账号已停用或隔离，不自动续期', not_supported: '不符合自动续期条件',
    outside_refresh_window: '未进入续期窗口或没有可判断的到期时间', state_changed_or_locked: '账号状态已变化、已由其他路径处理或续期锁占用',
    cycle_stopped_or_provider_paused: '本轮已停止或提供方保护暂停', scan_incomplete: '检查未完成，可能超时、重启或读取异常', audit_write_failed: '日志写入异常，统计可能不完整'
  }
}
