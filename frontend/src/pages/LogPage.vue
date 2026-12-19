<template>
  <section class="panel">
    <div class="panel-head">
      <h2>最近访问</h2>
      <span class="panel-meta">最近 200 条 · 事件推送</span>
    </div>
    <p class="hint">来自 logs/xpilot-access.log，显示每个连接的实际走向。</p>
    <div class="logbar">
      <input v-model="filter" type="text" placeholder="过滤：输入域名 / IP / proxy / direct 等关键字" />
      <span id="logStat">{{ logStat }}</span>
    </div>
    <table class="log-tbl">
      <thead><tr><th>时间</th><th>来源</th><th>目标</th><th>走向</th></tr></thead>
      <tbody>
        <tr v-for="(row, i) in view" :key="i">
          <td class="t">{{ row[0].slice(5, 19) }}</td>
          <td class="src" :title="row[1]">{{ row[1] }}</td>
          <td class="tgt">{{ row[2] }}</td>
          <td class="o"><span class="badge" :class="badgeClass(row[3])" :title="row[3] || '未知'">{{ row[3] || '未知' }}</span></td>
        </tr>
      </tbody>
    </table>
    <div v-if="!view.length" class="note">暂无日志：还没有请求经过本地代理，或日志文件尚未生成。</div>
  </section>
</template>

<script setup>
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { Events } from '@wailsio/runtime'

const LOG_MAX = 200
const rows = ref([])
const filter = ref('')
let loading = false
let offEvents = null

async function loadRows() {
  if (loading || document.hidden) return
  loading = true
  try {
    const resp = await fetch('/api/access-log', { cache: 'no-store' })
    if (!resp.ok) throw new Error('HTTP ' + resp.status)
    const data = await resp.json()
    rows.value = Array.isArray(data) ? data.slice(0, LOG_MAX) : []
  } catch (err) {
    // 拉取失败时保留上一次成功的数据，避免表格闪成空
  } finally {
    loading = false
  }
}

onMounted(() => {
  loadRows()
  // 后端把高频新日志合并后发一次 xpilot:access-log 事件，这里收到后再拉取快照。
  offEvents = Events.On('xpilot:access-log', loadRows)
  document.addEventListener('visibilitychange', loadRows)
})
onUnmounted(() => {
  if (typeof offEvents === 'function') offEvents()
  offEvents = null
  document.removeEventListener('visibilitychange', loadRows)
})

const view = computed(() => {
  const q = filter.value.trim().toLowerCase()
  return q ? rows.value.filter(x => x.join(' ').toLowerCase().includes(q)) : rows.value
})
const logStat = computed(() => {
  const total = rows.value.length
  let np = 0, nd = 0
  for (const x of view.value) {
    if (x[3] === 'proxy') np++
    else if (x[3] === 'direct') nd++
  }
  const stat = filter.value.trim()
    ? view.value.length + '/' + total + ' 条'
    : (total >= LOG_MAX ? '最近 ' + total + ' 条' : '共 ' + total + ' 条')
  return stat + ' · proxy ' + np + ' · direct ' + nd + (total >= LOG_MAX ? ' · 更早记录未显示' : '')
})
function badgeClass(out) {
  return out === 'proxy' ? 'b-proxy'
    : out === 'direct' ? 'b-direct'
      : (out === 'block' || out === 'rejected') ? 'b-block' : 'b-other'
}
</script>
