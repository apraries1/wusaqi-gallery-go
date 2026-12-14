// 每日一图：接口地址与零点自动刷新计时（纯函数，便于单元测试）

export function dailyEndpoint(variant = 'compressed', token = '', origin = location.origin) {
  const url = new URL('/api/daily/image', origin)
  url.searchParams.set('variant', variant === 'original' ? 'original' : 'compressed')
  if (token) url.searchParams.set('token', token)
  return url.href
}

// 距离下一次切换还有多少毫秒。按服务器给出的当前时间计算，浏览器时钟不准也不会
// 提前刷新后反复请求；多等几秒再取，避开零点整秒。数据异常时一小时后重试。
export function msUntilSwitch(info, slack = 3000) {
  const next = Date.parse(info?.nextSwitchAt || ''), now = Date.parse(info?.serverTime || '')
  if (!Number.isFinite(next) || !Number.isFinite(now)) return 3600000
  return Math.min(Math.max(next - now + slack, 5000), 86400000 + slack)
}

// 切换时区标签：nextSwitchAt 形如 2026-12-12T00:00:00+08:00 → UTC+08:00
export function switchZone(info) {
  const m = /(Z|[+-]\d{2}:\d{2})$/.exec(info?.nextSwitchAt || '')
  if (!m) return ''
  return m[1] === 'Z' ? 'UTC' : 'UTC' + m[1]
}
