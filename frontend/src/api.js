// 纯 fetch 封装：token 由调用方显式传入，避免与 auth.js 循环依赖
import { t } from './i18n.js'
import { prepareMedia } from './media.js'

// 全局 401 通知：由 App.vue 注册，用于提示「登录已失效」
let unauthHandler = null
export const setUnauthHandler = (fn) => { unauthHandler = fn }

const json = async (res, opts = {}) => {
  if (!res.ok) {
    const d = await res.json().catch(() => ({}))
    // 后端消息是中文原文，统一过一遍 i18n 表（未收录则原样显示）
    const err = new Error(t(d.detail || d.error || res.statusText))
    err.status = res.status
    if (res.status === 401 && !opts.noUnauth && unauthHandler) {
      try { unauthHandler(err) } catch { /* 忽略回调异常 */ }
    }
    throw err
  }
  return prepareMedia(await res.json())
}

// 没 token 就不要发空的 "Bearer "（后端会当成匿名 → 401 login required）
const auth = (token) => (token ? { Authorization: `Bearer ${token}` } : {})

// ---------- 站点 ----------
export const getPublicSettings = () =>
  fetch('/api/public/settings', { cache: 'no-store' }).then(json)
export const getTags = (token = '', includePrivate = false) => fetch('/api/tags' + (includePrivate ? '?include_private=1' : ''), { headers: auth(token) }).then(json)
export const getAdminTags = token => fetch('/api/admin/tags', { headers: auth(token) }).then(json)

export const getImages = ({ page = 1, limit = 36, cursor = '', tag = '', mine = false, token = '', includePrivate = false, signal } = {}) => {
  const q = new URLSearchParams({ page, limit })
  if (cursor) q.set('cursor', cursor)
  if (tag) q.set('tag', tag)
  if (mine) q.set('mine', '1')
  if (includePrivate) q.set('include_private', '1')
  return fetch(`/api/images?${q}`, { headers: auth(token), signal }).then(json)
}

// ---------- 账号 ----------
export const login = (username, password, remember) =>
  fetch('/api/auth/login', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ username, password, remember: !!remember }),
  }).then(r => json(r, { noUnauth: true }))   // 密码输错不算「会话失效」

export const logout = (token) =>
  fetch('/api/auth/logout', { method: 'POST', headers: auth(token) }).then(json)

export const me = (token, { noUnauth = false } = {}) =>
  fetch('/api/auth/me', { headers: auth(token) }).then(r => json(r, { noUnauth }))

export const changePassword = (token, oldPwd, newPwd) =>
  fetch('/api/auth/password', {
    method: 'POST',
    headers: { ...auth(token), 'Content-Type': 'application/json' },
    body: JSON.stringify({ old: oldPwd, new: newPwd }),
  }).then(r => json(r, { noUnauth: true }))

// ---------- 随机图 ----------
export const getRandomToken = token => fetch('/api/auth/random-token', {headers:auth(token),cache:'no-store'}).then(json)

export const getRandom = (variant, token, tag = '') =>
  fetch(`/api/random?${new URLSearchParams({ variant, ...(tag ? { tag } : {}) })}`, { headers: auth(token) }).then(json)

export const randomImageUrl = (variant, tag = '') => `/api/random/image?${new URLSearchParams({ variant, ...(tag ? { tag } : {}) })}`

// ---------- 每日一图 ----------
// 全站当天固定一张；daily 字段含日期、轮次进度、下次切换时间与是否可手动切换
export const getDaily = (token) =>
  fetch('/api/daily', { headers: auth(token), cache: 'no-store' }).then(json)

// 管理员：不喜欢当前这张，换成本轮下一张（全站同步）
export const nextDaily = (token, current) =>
  fetch('/api/daily/next' + (current ? '?' + new URLSearchParams({ current }) : ''),
    { method: 'POST', headers: auth(token) }).then(json)

// ---------- 图片 ----------
export async function uploadSessionRequest(token, method, path, value, headers = {}, signal) {
  const controller = new AbortController()
  const abort = () => controller.abort()
  if (signal?.aborted) abort()
  else signal?.addEventListener('abort', abort, { once: true })
  const timer = setTimeout(abort, 60000)
  const binary = value instanceof Blob
  try {
    return await fetch(path, { method, signal: controller.signal,
      headers: { ...auth(token), ...(value !== undefined && !binary ? { 'Content-Type': 'application/json' } : {}), ...headers },
      body: value === undefined ? undefined : binary ? value : JSON.stringify(value),
    }).then(json)
  } finally { clearTimeout(timer); signal?.removeEventListener('abort', abort) }
}
export const repairQueue = (token, action = '', batchSize = 5, mode = 'repair') =>
  fetch('/api/admin/local/repair' + (action && action !== 'start' ? '/' + action : ''), {
    method: action ? 'POST' : 'GET', headers: { ...auth(token), 'Content-Type': 'application/json' },
    ...(['start', 'resume', 'retry-failed'].includes(action) ? { body: JSON.stringify({ batchSize, mode }) } : {}),
  }).then(json)

export const patchImage = (token, id, payload) =>
  fetch(`/api/images/${id}`, {
    method: 'PATCH',
    headers: { ...auth(token), 'Content-Type': 'application/json' },
    body: JSON.stringify(payload),
  }).then(json)

export const deleteImage = (token, id) =>
  fetch(`/api/images/${id}`, { method: 'DELETE', headers: auth(token) }).then(json)

export const batchImages = (token, ids, method, tag) =>
  fetch('/api/images/batch', { method, headers: { ...auth(token), 'Content-Type': 'application/json' },
    body: JSON.stringify({ ids, ...(tag !== undefined ? { tag } : {}) }) }).then(json)

export async function downloadImages(token, ids) {
  const res = await fetch('/api/images/batch/download', { method: 'POST',
    headers: { ...auth(token), 'Content-Type': 'application/json' }, body: JSON.stringify({ ids }) })
  if (!res.ok) return json(res)
  const blob = await res.blob()
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = `wusaqi-images-${Date.now()}.zip`
  document.body.appendChild(a); a.click(); a.remove()
  setTimeout(() => URL.revokeObjectURL(url), 10000)
}

export const inspectIndex = (token) => fetch('/api/admin/local/index', { headers: auth(token) }).then(json)
export const rebuildIndex = (token) => fetch('/api/admin/local/rebuild', { method: 'POST', headers: auth(token) }).then(json)
export const clearDerived = (token) => fetch('/api/admin/local/clear-derived', { method: 'POST',
  headers: { ...auth(token), 'Content-Type': 'application/json' }, body: JSON.stringify({ confirm: 'clear-derived' }) }).then(json)

// ---------- 后台 ----------
export const getSettings = (token) =>
  fetch('/api/admin/settings', { headers: auth(token) }).then(json)

export const telegramStatus = token =>
  fetch('/api/admin/telegram/status', { headers: auth(token), cache: 'no-store' }).then(json)
export const telegramAction = (token, action, value = {}) =>
  fetch('/api/admin/telegram/' + action, { method: 'POST',
    headers: { ...auth(token), 'Content-Type': 'application/json' }, body: JSON.stringify(value),
  }).then(json)

// 压缩方案运行态：自动探测结果 + 各档位参数 + 支持的格式
export const getSystem = (token) =>
  fetch('/api/admin/system', { headers: auth(token) }).then(json)

export const saveSettings = (token, patch) =>
  fetch('/api/admin/settings', {
    method: 'PUT',
    headers: { ...auth(token), 'Content-Type': 'application/json' },
    body: JSON.stringify(patch),
  }).then(json)

// 本地图库：扫描 data/uploads 里未入库的原图（dryRun=true 只预览）
export const scanLocal = (token, dryRun = true, limit = 50) =>
  fetch(`/api/admin/local/scan?dry_run=${dryRun}&limit=${limit}`, {
    method: 'GET', headers: auth(token),
  }).then(json)

// 本地图库：后台全量导入任务（一次点按清空全部待导入 + 失败队列自动重试）
export const startLocalImport = (token) =>
  fetch('/api/admin/local/import', { method: 'POST', headers: auth(token) }).then(json)
export const localImportStatus = (token) =>
  fetch('/api/admin/local/status', { headers: auth(token) }).then(json)
export const cancelLocalImport = (token) =>
  fetch('/api/admin/local/import/cancel', { method: 'POST', headers: auth(token) }).then(json)

// 补生成缺失的压缩版/缩略图（limit = 单次张数，低配机器建议 3~5）
export const compressLocal = (token, dryRun = true, limit = 5) =>
  fetch(`/api/admin/local/compress?dry_run=${dryRun}&limit=${limit}`, {
    method: 'POST', headers: auth(token),
  }).then(json)

export const getBans = (token) =>
  fetch('/api/admin/bans', { headers: auth(token) }).then(json)

// 封禁 / 白名单 / 黑名单
export const banIp = (token, ip, minutes, reason) =>
  fetch('/api/admin/bans', {
    method: 'POST',
    headers: { ...auth(token), 'Content-Type': 'application/json' },
    body: JSON.stringify({ ip, minutes, reason }),
  }).then(json)

export const unbanIp = (token, ip) =>
  fetch(`/api/admin/bans/${encodeURIComponent(ip)}`, {
    method: 'DELETE', headers: auth(token),
  }).then(json)

export const addWhitelist = (token, pattern, note) =>
  fetch('/api/admin/whitelist', {
    method: 'POST',
    headers: { ...auth(token), 'Content-Type': 'application/json' },
    body: JSON.stringify({ pattern, note }),
  }).then(json)

export const removeWhitelist = (token, pattern) =>
  fetch(`/api/admin/whitelist/${encodeURIComponent(pattern)}`, {
    method: 'DELETE', headers: auth(token),
  }).then(json)

export const addBlacklist = (token, pattern, note) =>
  fetch('/api/admin/blacklist', {
    method: 'POST',
    headers: { ...auth(token), 'Content-Type': 'application/json' },
    body: JSON.stringify({ pattern, note }),
  }).then(json)

export const removeBlacklist = (token, pattern) =>
  fetch(`/api/admin/blacklist/${encodeURIComponent(pattern)}`, {
    method: 'DELETE', headers: auth(token),
  }).then(json)

// ---------- 备份 / 恢复 ----------
export const getBackupStats = (token) =>
  fetch('/api/admin/backup/stats', { headers: auth(token) }).then(json)

// 下载备份：必须带 Authorization，所以走 fetch → blob → 本地保存
export async function downloadBackup(token) {
  const res = await fetch('/api/admin/backup', { headers: auth(token) })
  if (!res.ok) {
    const d = await res.json().catch(() => ({}))
    const err = new Error(t(d.detail || d.error || res.statusText))
    err.status = res.status
    throw err
  }
  const blob = await res.blob()
  const cd = res.headers.get('Content-Disposition') || ''
  const m = cd.match(/filename="([^"]+)"/)
  const name = m ? m[1] : `wusaqi-backup-${Date.now()}.zip`
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = name
  document.body.appendChild(a)
  a.click()
  a.remove()
  setTimeout(() => URL.revokeObjectURL(url), 10000)
  return { name, bytes: blob.size }
}

export async function restoreBackup(token, file) {
  const fd = new FormData()
  fd.append('file', file)
  const res = await fetch('/api/admin/restore', {
    method: 'POST', headers: auth(token), body: fd,
  })
  return json(res, { noUnauth: true })
}

// 访问统计（最近 3 天 PV/UV、Top IP 与归属地、热门接口）
export const getStats = (token) =>
  fetch('/api/admin/stats', { headers: auth(token) }).then(json)

// 通知测试（按后台「通知」配置发一条测试消息）
export const testNotify = (token, payload = {}) =>
  fetch('/api/admin/notify/test', { method: 'POST', headers: { ...auth(token), 'Content-Type': 'application/json' }, body: JSON.stringify(payload) }).then(json)

// ---------- 用户管理 ----------
export const listUsers = (token) =>
  fetch('/api/users', { headers: auth(token) }).then(json)

export const createUser = (token, payload) =>
  fetch('/api/users', {
    method: 'POST',
    headers: { ...auth(token), 'Content-Type': 'application/json' },
    body: JSON.stringify(payload),
  }).then(json)

export const updateUser = (token, id, payload) =>
  fetch(`/api/users/${id}`, {
    method: 'PATCH',
    headers: { ...auth(token), 'Content-Type': 'application/json' },
    body: JSON.stringify(payload),
  }).then(json)

export const deleteUser = (token, id, purge = false) =>
  fetch(`/api/users/${id}?purge=${purge ? 'true' : 'false'}`, {
    method: 'DELETE', headers: auth(token),
  }).then(json)

export async function copyText(text) {
  try {
    await navigator.clipboard.writeText(text)
    return true
  } catch {
    const ta = document.createElement('textarea')
    ta.value = text
    document.body.appendChild(ta)
    ta.select()
    const copied = document.execCommand('copy')
    ta.remove()
    if (!copied) throw new Error(t('复制失败，请手动复制链接'))
    return true
  }
}

export const fmtSize = (b) => {
  if (b === null || b === undefined) return '-'
  if (b < 1024) return `${b} B`
  if (b < 1024 * 1024) return `${(b / 1024).toFixed(0)} KB`
  if (b < 1024 * 1024 * 1024) return `${(b / 1024 / 1024).toFixed(1)} MB`
  return `${(b / 1024 / 1024 / 1024).toFixed(2)} GB`
}
