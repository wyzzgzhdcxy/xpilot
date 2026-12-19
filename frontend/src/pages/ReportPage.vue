<template>
  <section class="panel">
    <div class="panel-head">
      <h2>选点报告</h2>
      <div class="report-toolbar">
        <select v-if="reports.length" v-model.number="selectedId" @change="loadDetail">
          <option v-for="r in reports" :key="r.id" :value="r.id">
            {{ fmtTime(r.started) }} · {{ r.ok ? (r.winner || '成功') : '失败' }}
          </option>
        </select>
        <button class="ghost-btn" :disabled="loadingList" @click="loadList()">{{ loadingList ? '刷新中…' : '刷新' }}</button>
      </div>
    </div>

    <div v-if="error" class="report-empty">{{ error }}</div>
    <div v-else-if="!loadingList && !reports.length" class="report-empty">
      暂无选点报告，完成一次选点后会显示在这里。
    </div>
    <div v-else-if="!report" class="report-empty">加载中…</div>
    <template v-else>
      <div class="report-meta">
        <span>开始 {{ fmtTime(report.started) }}</span>
        <span>耗时 {{ durationText(report.durationSec) }}</span>
        <span>协议过滤 {{ report.proto || '—' }}</span>
        <span>国家筛选 {{ countryText(report.country) }}</span>
        <span v-if="report.latencyURL">探测 {{ report.latencyURL }}（超时 {{ report.maxLatencyMs || '—' }}ms）</span>
        <span class="pill" :class="report.ok ? 'live' : 'fail'">{{ report.ok ? '成功' : '失败' }}</span>
      </div>
      <div v-if="report.error" class="report-error">{{ report.error }}</div>

      <div v-if="winner" class="report-winner">
        <div class="report-winner-k">最终节点</div>
        <div class="report-winner-name">{{ winner.name || report.winner }}</div>
        <div class="report-winner-meta">
          服务器 {{ winner.addr || '—' }} ｜ 延迟 {{ latText(winner) }} ｜ 下载速度 {{ speedLabel(winner) }}
        </div>
      </div>

      <div class="report-stats">
        <div class="report-stat"><b>{{ report.subsOk }}/{{ report.subsTotal }}</b><span>订阅源成功</span></div>
        <div class="report-stat"><b>{{ report.totalRaw }}</b><span>原始节点</span></div>
        <div class="report-stat"><b>{{ report.deduped }}</b><span>去重后</span></div>
        <div class="report-stat"><b>{{ report.tcpPassed }}</b><span>TCP 连通</span></div>
        <div class="report-stat"><b>{{ report.verified }}</b><span>xray 验证通过</span></div>
        <div class="report-stat"><b class="bad">{{ tcpFailed }}</b><span>TCP 不通</span></div>
        <div class="report-stat"><b class="bad">{{ xrayFailed }}</b><span>xray 验证失败</span></div>
        <div class="report-stat"><b class="bad">{{ downloadFailed }}</b><span>下载失败</span></div>
      </div>

      <template v-if="report.subs && report.subs.length">
        <h3 class="report-title">订阅源</h3>
        <table class="report-table">
          <thead><tr><th>订阅地址</th><th>状态</th><th>获取节点数</th><th>错误信息</th></tr></thead>
          <tbody>
            <tr v-for="(s, i) in report.subs" :key="i">
              <td class="name" :title="s.url">{{ s.url }}</td>
              <td><span class="badge" :class="s.ok ? 'b-ok' : 'b-fail'">{{ s.ok ? '成功' : '失败' }}</span></td>
              <td>{{ s.count }}</td>
              <td class="addr">{{ s.ok ? '-' : s.err }}</td>
            </tr>
          </tbody>
        </table>
        <p class="hint">
          原始节点 {{ report.totalRaw }} 个，无法解析地址 {{ report.unparsed }} 个，
          按 服务器:端口 去重后 {{ report.deduped }} 个，订阅失败 {{ report.fetchFailed }} 个。
        </p>
      </template>

      <template v-if="latNodes.length">
        <h3 class="report-title">延迟对比（验证通过的节点，越短越好）</h3>
        <div class="report-chart">
          <div v-for="n in latNodes" :key="'lat-' + n.name + n.addr" class="row">
            <div class="lbl" :title="n.name">{{ n.name }}</div>
            <div class="track"><i :style="{ width: latPct(n.latencyMs) + '%', background: latColor(n.latencyMs) }"></i></div>
            <div class="val">{{ Math.round(n.latencyMs) }} ms</div>
          </div>
        </div>
      </template>

      <template v-if="speedNodes.length">
        <h3 class="report-title">下载速度对比（实测候选节点）</h3>
        <div class="report-chart">
          <div v-for="n in speedNodes" :key="'spd-' + n.name + n.addr" class="row">
            <div class="lbl" :title="n.name">{{ n.name }}</div>
            <div class="track"><i :style="{ width: speedPct(n.speedBps) + '%', background: n.winner ? '#16a34a' : '#3b82f6' }"></i></div>
            <div class="val">{{ speedLabel(n) }}</div>
          </div>
        </div>
      </template>

      <template v-if="report.nodes && report.nodes.length">
        <h3 class="report-title">节点明细（共 {{ report.nodes.length }} 个）</h3>
        <table class="report-table">
          <thead>
            <tr><th>#</th><th>节点</th><th>服务器</th><th>TCP</th><th>延迟</th><th>丢包率</th><th>下载速度</th><th>状态</th></tr>
          </thead>
          <tbody>
            <template v-for="(n, i) in sortedNodes" :key="i">
              <tr :class="{ winner: n.winner }">
                <td>{{ i + 1 }}</td>
                <td class="name" :title="n.name">{{ n.name }}</td>
                <td class="addr">{{ n.addr || '(无法解析地址)' }}</td>
                <td>{{ n.tcpText || '-' }}</td>
                <td>
                  {{ latText(n) }}
                  <div v-if="n.xrayTested && n.latencyOk" class="mini-bar">
                    <i :style="{ width: latPct(n.latencyMs) + '%', background: latColor(n.latencyMs) }"></i>
                  </div>
                </td>
                <td>{{ lossText(n) }}</td>
                <td>
                  {{ speedLabel(n) }}
                  <div v-if="n.speedBps > 0" class="mini-bar">
                    <i :style="{ width: speedPct(n.speedBps) + '%', background: n.winner ? '#16a34a' : '#3b82f6' }"></i>
                  </div>
                </td>
                <td>
                  <span class="badge" :class="nodeStatus(n).cls" :title="nodeStatus(n).title || ''">{{ nodeStatus(n).text }}</span>
                </td>
              </tr>
              <tr v-if="failureReason(n)" class="reason-row">
                <td></td>
                <td colspan="7" class="reason-cell">失败原因：{{ failureReason(n) }}</td>
              </tr>
            </template>
          </tbody>
        </table>
      </template>
    </template>
  </section>
</template>

<script setup>
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { Events } from '@wailsio/runtime'
import { fmtTime, fmtSpeed } from '../format'

const reports = ref([])
const selectedId = ref(null)
const report = ref(null)
const loadingList = ref(false)
const error = ref('')
let polling = false
let offEvents = null
let lastLatestId = null

async function fetchJSON(url) {
  const resp = await fetch(url, { cache: 'no-store' })
  if (!resp.ok) throw new Error('HTTP ' + resp.status)
  return resp.json()
}

async function loadList(auto = false) {
  if (auto && polling) return
  polling = true
  if (!auto) {
    loadingList.value = true
    error.value = ''
  }
  try {
    const data = await fetchJSON('/api/reports')
    if (!data.ok) throw new Error(data.error || '读取报告列表失败')
    const list = data.reports || []
    reports.value = list
    if (!list.length) {
      selectedId.value = null
      report.value = null
      return
    }
    const latest = list[0].id
    const sel = selectedId.value
    const previousLatest = lastLatestId
    lastLatestId = latest
    const wasFollowingLatest = sel === null || sel === previousLatest
    if (sel === null || !list.some(r => r.id === sel) || (auto && wasFollowingLatest && latest !== sel)) {
      selectedId.value = latest
      await loadDetail()
    } else if (auto && sel === latest) {
      await loadDetail()
    }
  } catch (e) {
    if (!auto) error.value = '读取报告列表失败：' + e.message
  } finally {
    polling = false
    if (!auto) loadingList.value = false
  }
}

async function loadDetail() {
  if (!selectedId.value) return
  try {
    const data = await fetchJSON('/api/report?id=' + selectedId.value)
    if (!data.ok) throw new Error(data.error || '读取报告失败')
    report.value = data.report
    error.value = ''
  } catch (e) {
    report.value = null
    error.value = '读取报告失败：' + e.message
  }
}

onMounted(() => {
  loadList()
  offEvents = Events.On('xpilot:report', () => loadList(true))
  document.addEventListener('visibilitychange', onVisibility)
})
onUnmounted(() => {
  if (typeof offEvents === 'function') offEvents()
  offEvents = null
  document.removeEventListener('visibilitychange', onVisibility)
})

function onVisibility() {
  if (!document.hidden) loadList(true)
}

const nodes = computed(() => report.value?.nodes || [])
const winner = computed(() => nodes.value.find(n => n.winner) || null)

const latNodes = computed(() =>
  nodes.value
    .filter(n => n.xrayTested && n.latencyOk && n.latencyMs > 0)
    .sort((a, b) => a.latencyMs - b.latencyMs)
)
const maxLat = computed(() => Math.max(1, ...latNodes.value.map(n => n.latencyMs)))

const speedNodes = computed(() =>
  nodes.value.filter(n => n.speedBps > 0).sort((a, b) => b.speedBps - a.speedBps)
)
const maxSpeed = computed(() => Math.max(1, ...speedNodes.value.map(n => n.speedBps)))

const sortedNodes = computed(() => {
  const rank = (n) => {
    if (n.winner) return 0
    if (n.xrayTested && n.latencyOk) return 1
    if (n.xrayTested) return 2
    return 3
  }
  return [...nodes.value].sort((a, b) => {
    const d = rank(a) - rank(b)
    if (d !== 0) return d
    return (a.latencyOk ? a.latencyMs : Infinity) - (b.latencyOk ? b.latencyMs : Infinity)
  })
})

const tcpFailed = computed(() => nodes.value.filter(n => !n.tcpOk).length)
const xrayFailed = computed(() => nodes.value.filter(n => n.xrayTested && !n.latencyOk).length)
const downloadFailed = computed(() => nodes.value.filter(n => {
  const e = n.errText || ''
  return e.startsWith('下载失败') || e.startsWith('下载测速失败')
}).length)

function latPct(ms) {
  return Math.max(0, Math.min(100, 100 * ms / maxLat.value))
}
function speedPct(bps) {
  return Math.max(0, Math.min(100, 100 * bps / maxSpeed.value))
}
function latColor(ms) {
  if (ms < 150) return '#16a34a'
  if (ms < 300) return '#d97706'
  return '#dc2626'
}
function latText(n) {
  if (!n.xrayTested) return '-'
  return n.latencyOk ? Math.round(n.latencyMs) + ' ms' : '超时'
}
function lossText(n) {
  if (!n.xrayTested) return '-'
  return Math.round((n.packetLoss || 0) * 100) + '%'
}
function speedLabel(n) {
  if (!n.speedBps || n.speedBps <= 0) return '-'
  return n.speedText || fmtSpeed(n.speedBps)
}
function durationText(sec) {
  if (!sec || sec <= 0) return '—'
  if (sec < 60) return Math.round(sec) + ' 秒'
  const m = Math.floor(sec / 60)
  const s = Math.round(sec % 60)
  return m + ' 分 ' + s + ' 秒'
}
function countryText(c) {
  return c === 'us' ? '美国' : c === 'jp' ? '日本' : '全部'
}
function nodeStatus(n) {
  if (n.winner) return { cls: 'b-final', text: '最终节点' }
  if ((n.errText || '').startsWith('下载失败')) return { cls: 'b-fail', text: '下载失败', title: n.errText }
  if (n.candidate) return { cls: 'b-cand', text: '候选' }
  if (n.xrayTested && n.latencyOk) return { cls: 'b-ok', text: '通过' }
  if (n.xrayTested) return { cls: 'b-fail', text: '验证失败', title: n.errText }
  if (n.errText) return { cls: 'b-fail', text: '失败', title: n.errText }
  if (!n.tcpOk) return { cls: 'b-gray', text: 'TCP 不通' }
  return { cls: 'b-gray', text: '未验证' }
}

// failureReason 返回给用户看的失败原因：优先展示后端记录的具体错误，
// 老报告没有 TCP 详细错误时退回通用文案。
function failureReason(n) {
  if (n.winner) return ''
  if (!n.tcpOk) return n.tcpErr || 'TCP 连接失败'
  if (n.errText) return n.errText
  if (n.xrayTested && !n.latencyOk) return 'xray 验证失败'
  if (!n.xrayTested) return '未进行 xray 验证'
  return ''
}
</script>
