import test from 'node:test'
import assert from 'node:assert/strict'
import { dailyEndpoint, msUntilSwitch, switchZone } from '../src/daily.js'

test('daily endpoints use the current origin and only carry a token when asked', () => {
  const personal = new URL(dailyEndpoint('original', 'fixture-read-only', 'https://images.example:8443'))
  assert.equal(personal.origin, 'https://images.example:8443')
  assert.equal(personal.pathname, '/api/daily/image')
  assert.equal(personal.searchParams.get('variant'), 'original')
  assert.equal(personal.searchParams.get('token'), 'fixture-read-only')
  assert.equal(dailyEndpoint('anything', '', 'http://192.0.2.10:8300'), 'http://192.0.2.10:8300/api/daily/image?variant=compressed')
})

test('midnight refresh follows the server clock, not the browser clock', () => {
  const info = { serverTime: '2026-12-11T23:59:00+08:00', nextSwitchAt: '2026-12-12T00:00:00+08:00' }
  assert.equal(msUntilSwitch(info), 63000)
  // A browser clock that runs ahead must not cause an early refresh loop.
  assert.equal(msUntilSwitch({ serverTime: '2026-12-12T00:00:00+08:00', nextSwitchAt: '2026-12-12T00:00:00+08:00' }), 5000)
  assert.equal(msUntilSwitch({ serverTime: '2026-12-11T00:00:01+08:00', nextSwitchAt: '2026-12-12T00:00:00+08:00' }, 0), 86399000)
  assert.equal(msUntilSwitch({}), 3600000)
  assert.equal(msUntilSwitch(null), 3600000)
})

test('switch time zone label comes from the server offset', () => {
  assert.equal(switchZone({ nextSwitchAt: '2026-12-12T00:00:00+08:00' }), 'UTC+08:00')
  assert.equal(switchZone({ nextSwitchAt: '2026-12-12T00:00:00Z' }), 'UTC')
  assert.equal(switchZone({ nextSwitchAt: '' }), '')
})

test('daily progress text is translated with its numbers', async () => {
  const values = new Map()
  globalThis.localStorage = { getItem: key => values.get(key) ?? null, setItem: (key, value) => values.set(key, String(value)), removeItem: key => values.delete(key) }
  globalThis.document = { documentElement: { lang: 'zh-CN', dataset: {} }, createElement: () => ({}) }
  const { t, setLang } = await import('../src/i18n.js')
  assert.equal(t('第 3 轮 · 本轮第 5 / 120 张'), '第 3 轮 · 本轮第 5 / 120 张')
  setLang('en')
  assert.equal(t('第 3 轮 · 本轮第 5 / 120 张'), 'Round 3 · 5 of 120')
  assert.equal(t('每天 00:00（UTC+08:00）自动更换'), 'Changes automatically at 00:00 (UTC+08:00) every day')
  assert.equal(t('每日一图'), 'Daily image')
  setLang('zh')
})
