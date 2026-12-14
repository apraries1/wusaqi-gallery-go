<script setup>
import { shareUrl as mediaShareUrl } from '../media.js'
import { ref, computed, watch, onMounted, onUnmounted } from 'vue'
import { getDaily, nextDaily, copyText, getRandomToken } from '../api.js'
import { absUrl, site } from '../site.js'
import { store } from '../auth.js'
import { t } from '../i18n.js'
import { dailyEndpoint, msUntilSwitch, switchZone } from '../daily.js'
const shareUrl = (item, variant) => mediaShareUrl(item, variant, store.ok)

const variant = ref('compressed')
const item = ref(null)
const loading = ref(false)
const skipping = ref(false)
const error = ref('')
const message = ref('')
const apiBusy = ref(false)
const personalToken = ref('')
const tokenLoading = ref(false)
const info = computed(() => item.value?.daily || null)
const zone = computed(() => switchZone(info.value))
const publicAvailable = computed(() => site.site_public === '1' && site.external_links_enabled === '1')
const publicEndpoint = computed(() => dailyEndpoint(variant.value))

watch(() => store.ok ? store.token : '', async current => {
  personalToken.value = ''
  if (!current) { tokenLoading.value = false; return }
  tokenLoading.value = true
  try { const result = await getRandomToken(current); if (store.token === current && store.ok) personalToken.value = result.token }
  catch (e) { if (store.token === current) message.value = e.message }
  finally { if (store.token === current) tokenLoading.value = false }
}, { immediate: true })

// 零点后自动取新图：按服务器的切换时间定时；页面休眠/切到后台错过定时，回到前台时补取。
let version = 0
let timer = 0
function schedule(wait) {
  clearTimeout(timer)
  timer = setTimeout(load, wait)
}
async function load() {
  clearTimeout(timer)
  const current = ++version
  loading.value = !item.value // 零点刷新时先保留旧图，新图到了再替换，避免闪烁
  error.value = ''
  try {
    const result = await getDaily(store.token)
    if (current !== version) return
    if (item.value && item.value.id !== result.id) message.value = ''
    item.value = result
    schedule(msUntilSwitch(result.daily))
  } catch (e) {
    if (current !== version) return
    item.value = null
    if (e.status !== 404) error.value = e.status === 429 ? t('请求太频繁，已被临时封禁') : e.message
    schedule(300000) // 出错或暂无图片时五分钟后再试，过夜挂着的页面不会停在旧的一天
  } finally { if (current === version) loading.value = false }
}
async function skip() {
  if (skipping.value || !item.value) return
  clearTimeout(timer)
  skipping.value = true
  message.value = ''
  const current = ++version
  try {
    const result = await nextDaily(store.token, item.value.id)
    if (current !== version) return
    item.value = result
    schedule(msUntilSwitch(result.daily))
    message.value = t('已换成下一张，全站同步更新')
  } catch (e) {
    if (current !== version) return
    message.value = e.message
    // 只重新读取，不重复提交换图请求。即使换图时遇到零点或断网，也会恢复定时器。
    if (e.status === 429) schedule(300000)
    else await load()
  }
  finally { skipping.value = false }
}
function onVisible() {
  if (document.visibilityState === 'visible' && !skipping.value && !loading.value && !error.value) load()
}
function src(it) {
  return variant.value === 'original' ? it.url : (it.compressed || it.url)
}
async function copy(v) {
  try {
    const path = shareUrl(item.value, v) || (v === 'compressed' ? shareUrl(item.value, 'original') : '')
    if (!path) { message.value = t('此图片未开放外链'); return }
    await copyText(absUrl(path))
    message.value = t('已复制链接')
  } catch (e) { message.value = e.message }
}
async function copyEndpoint(personal = !!store.token) {
  if (apiBusy.value) return
  apiBusy.value = true
  try {
    let token = ''
    if (personal) {
      const current = store.token
      if (!personalToken.value) { const result = await getRandomToken(current); if (store.token !== current) return; personalToken.value = result.token }
      token = personalToken.value
    }
    await copyText(dailyEndpoint(variant.value, token))
    message.value = t(personal ? '已复制个人每日一图接口' : '已复制公开每日一图接口')
  } catch (e) { message.value = e.message } finally { apiBusy.value = false }
}

load()
// 登录或退出后重新读取，以更新「换一张」权限
watch(() => store.ok, () => load())
onMounted(() => document.addEventListener('visibilitychange', onVisible))
onUnmounted(() => {
  version++
  clearTimeout(timer)
  document.removeEventListener('visibilitychange', onVisible)
})
</script>

<template>
  <div class="randbox daily-box">
    <h2 class="page-title">{{ t('每日一图') }}<template v-if="info"> · {{ info.date }}</template></h2>
    <p v-if="info" class="muted daily-meta">
      {{ t(`第 ${info.round} 轮 · 本轮第 ${info.position} / ${info.total} 张`) }} ·
      {{ zone ? t(`每天 00:00（${zone}）自动更换`) : t('每天 00:00 自动更换') }}
    </p>
    <div class="actions">
      <label><input type="radio" value="compressed" v-model="variant" /> {{ t('压缩图（省流量）') }}</label>
      <label><input type="radio" value="original" v-model="variant" /> {{ t('原始图') }}</label>
    </div>

    <div class="random-stage" aria-live="polite" :aria-busy="loading || skipping">
      <div v-if="loading" class="spinner"></div>
      <img v-else-if="item" :src="src(item)" :alt="item.origName || item.key" />
      <p v-else-if="error" class="tag-err" role="alert">{{ error }} <button class="ghost" @click="load">{{ t('重试加载') }}</button></p>
      <p v-else class="muted">{{ t('还没有图片') }}{{ t('，先去 Upload 传几张') }}</p>
    </div>

    <div class="actions" v-if="item">
      <button v-if="info?.canSkip" :disabled="skipping || info.total <= 1" :title="info.total <= 1 ? t('图库只有一张可用图片') : ''" @click="skip">
        {{ skipping ? t('切换中…') : t('不喜欢，换一张') }}
      </button>
      <button class="ghost" :disabled="!shareUrl(item, 'original')" @click="copy(variant)">{{ t('复制当前图 URL') }}</button>
      <button class="ghost" :disabled="!shareUrl(item, 'original')" @click="copy('original')">{{ t('复制原图 URL') }}</button>
      <a :href="src(item)" target="_blank" rel="noopener noreferrer" class="link-button">{{ t('新窗口打开') }}</a>
    </div>
    <p v-if="message" class="muted daily-note" role="status">{{ message }}</p>
    <p v-if="info && !info.canSkip" class="muted daily-note">{{ t('每日一图全站共用，由管理员手动切换。') }}</p>

    <section class="random-api panel">
      <h3>{{ t('每日一图接口') }}</h3>
      <p class="muted">{{ t('同一天内返回同一张图片，零点后自动换下一张；整轮看完前不重复。') }} {{ t('私密图片和禁止外链标签的图片不参与轮播。') }}</p>
      <p class="muted">{{ t(store.token ? '个人接口含只读取图 Token，修改密码后失效，账号停用期间不可用。请勿公开分享。' : '站点已开放，无需登录或 Token 即可获取每日一图。') }}</p>
      <code class="random-endpoint">{{ publicEndpoint }}{{ store.token ? '&token=••••••' : '' }}</code>
      <div class="actions">
        <button :disabled="apiBusy || tokenLoading || (!store.token && !publicAvailable)" @click="copyEndpoint()">{{ t(store.token ? '复制个人每日一图接口' : '复制每日一图接口') }}</button>
        <button v-if="store.token && publicAvailable" class="ghost" :disabled="apiBusy" @click="copyEndpoint(false)">{{ t('复制公开每日一图接口') }}</button>
      </div>
      <p v-if="!publicAvailable" class="muted">{{ t('公开接口需开启站点公开访问与图片外链；个人接口仍可凭 Token 取图。') }}</p>
    </section>
  </div>
</template>

<style scoped>
.daily-box .page-title { margin-bottom: 4px; }
.daily-meta { margin: 0 0 6px; font-size: 13px; line-height: 1.6; }
.daily-note { margin: 12px 0 0; font-size: 13px; line-height: 1.6; }
</style>
