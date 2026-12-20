<template>
  <div class="filecard">
    <div class="fhead">
      <b>PAC 域名列表</b>
      <span class="fpath">{{ path }}</span>
      <span id="pacCount" class="pachit">{{ countText }}</span>
      <input v-model="search" class="pacsearch" type="text" :disabled="domains === null" :placeholder="domains === null ? '当前 PAC 结构不支持搜索' : '搜索域名…'" autocomplete="off" />
    </div>
    <form v-if="domains !== null" class="pac-add" @submit.prevent="addDomain">
      <input v-model.trim="domain" aria-label="新域名" placeholder="例如 example.com" autocomplete="off" required :disabled="adding" />
      <button :disabled="adding || loading || !domain">{{ adding ? '添加中…' : '添加域名' }}</button>
      <span role="status" :class="{ error: addError }">{{ message || '输入域名即可匹配该域名及其子域名' }}</span>
    </form>
    <pre v-if="domains === null" class="pacsrc">{{ loading ? '加载中…' : (error || raw) }}</pre>
    <div v-else class="domlist" v-html="rendered"></div>
    <p class="note">域名清单保存在 xpilot.db 中，添加后自动刷新 PAC；也可点击顶部的“刷新 PAC”强制浏览器重新拉取。</p>
  </div>
</template>

<script setup>
import { computed, onMounted, ref, watch } from 'vue'
import { state, loadFile, post, refresh } from '../store'
import { esc } from '../format'

const PAC_RENDER_LIMIT = 200
const raw = ref('')
const domains = ref(null)
const path = ref('')
const search = ref('')
const loading = ref(true)
const error = ref('')

const domain = ref('')
const adding = ref(false)
const message = ref('')
const addError = ref(false)

async function addDomain() {
  if (!domain.value || adding.value) return
  adding.value = true
  message.value = ''
  try {
    const r = await post('/api/pac-domain', { domain: domain.value })
    if (!r.ok) throw new Error(r.error || '添加失败')
    domain.value = ''
    search.value = ''
    message.value = '已添加 ' + r.domain + '，PAC 已刷新'
    addError.value = false
    await Promise.all([load(), refresh()])
  } catch (e) {
    message.value = e.message
    addError.value = true
  } finally {
    adding.value = false
  }
}

onMounted(load)
// 标题栏「刷新 PAC」成功后重新读取 PAC 页面（等价于原控制台在 PAC 页时的 loadFile('pac')）。
watch(() => state.pacVersion, load)

async function load() {
  loading.value = true
  error.value = ''
  try {
    const r = await loadFile('pac', 'domains')
    if (!r.ok) {
      error.value = r.error || '读取失败'
      raw.value = ''
      domains.value = null
      return
    }
    path.value = r.path || ''
    raw.value = r.content || ''
    domains.value = r.domains ?? null
  } catch (e) {
    error.value = '读取失败：' + e.message
    domains.value = null
  } finally {
    loading.value = false
  }
}

const countText = computed(() => {
  if (domains.value === null) return ''
  const kw = search.value.trim().toLowerCase()
  if (!kw) return '共 ' + domains.value.length + ' 条'
  const n = domains.value.filter(d => d.toLowerCase().includes(kw)).length
  return n + ' / ' + domains.value.length + ' 条'
})
const rendered = computed(() => {
  if (domains.value === null) return ''
  const kw = search.value.trim().toLowerCase()
  let hit = kw ? domains.value.filter(d => d.toLowerCase().includes(kw)) : domains.value
  const more = hit.length - PAC_RENDER_LIMIT
  const shown = more > 0 ? hit.slice(0, PAC_RENDER_LIMIT) : hit
  if (!shown.length) return '没有匹配的域名'
  let html
  if (kw) {
    const re = new RegExp('(' + escapeRegExp(kw) + ')', 'ig')
    html = shown.map(d => esc(d).replace(re, '<mark>$1</mark>')).join(',')
  } else {
    html = esc(shown.join(','))
  }
  if (more > 0) {
    html += '<div class="pacmore">仅显示前 ' + PAC_RENDER_LIMIT + ' 条，还有 ' + more + ' 条未显示 —— 继续输入缩小范围</div>'
  }
  return html
})
function escapeRegExp(s) {
  return s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
}
</script>
