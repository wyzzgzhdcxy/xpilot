<template>
  <div>
    <div class="cards">
      <div class="card node-card">
        <div class="card-head">
          <span class="card-k">当前节点</span>
          <span v-if="state.current" class="pill live">运行中</span>
        </div>
        <div class="node-content">
          <div class="node-info">
            <template v-if="state.current">
              <div class="num">{{ state.current.name || state.currentAddr || '-' }}</div>
              <div class="lbl">{{ state.current.addr || state.currentAddr || '' }}</div>
              <div class="nmetrics">
                <div class="mi lat"><span class="lb">延迟</span><span class="vl">{{ latText(state.current) }}</span></div>
                <div class="mi spd"><span class="lb">下载速度</span><span class="vl">{{ speedText(state.current) }}</span></div>
              </div>
              <Sparkline :history="state.history" />
            </template>
            <template v-else>
              <div class="num">{{ state.currentAddr || '未连接' }}</div>
              <div class="lbl">等待选点</div>
            </template>
          </div>
          <div v-if="state.currentLink" class="node-qr">
            <img v-if="qrDataURL" :src="qrDataURL" alt="当前节点二维码" />
            <div v-else class="qr-placeholder">生成中…</div>
            <div class="qr-cap">v2rayNG 扫码导入</div>
          </div>
          <div v-else class="node-qr">
            <div class="qr-placeholder">暂无节点</div>
          </div>
        </div>
      </div>

      <div class="card status-card">
        <div class="card-head">
          <span class="card-k">选点状态</span>
        </div>
        <div class="status-line">
          <span v-if="state.running" class="spin"></span>
          <span class="status-text" :class="{ on: state.running }">{{ state.running ? '选点中' : '空闲' }}</span>
        </div>
        <div class="note">{{ statusNote }}</div>
        <div class="btns">
          <button :disabled="state.running" title="跳过体检,直接启动完整选点" @click="act('/api/run')">立即选点</button>
          <button :disabled="state.running" title="先体检当前节点,达标则跳过本轮" @click="act('/api/select-with-check')">先检查再选点</button>
          <button :disabled="state.running" @click="act('/api/default-node')">应用默认节点</button>
        </div>
      </div>
    </div>

    <section class="panel">
      <div class="panel-head">
        <h2>选点详情</h2>
        <span id="histStat" class="panel-meta">{{ historyStat }}</span>
      </div>
      <details class="strategy">
        <summary>调度策略 · 每 {{ interval }} 分钟体检当前节点</summary>
        <ProbeFlow :cfg="state.cfg" />
      </details>
      <div id="hist" class="hist">
        <div v-for="(row, i) in historyRows" :key="i" class="hist-row" :class="rowClass(row)">
          <div class="t">{{ row.t }}</div>
          <div class="m">
            <span v-if="row.kind === 'running'" class="spin"></span>
            <span v-if="row.dc" class="dc" :class="row.dc.cls">{{ row.dc.text }}</span>
            {{ row.m }}
          </div>
          <div class="lat">{{ row.lat }}</div>
          <div class="loss">{{ row.loss }}</div>
          <div class="spd">{{ row.spd }}</div>
        </div>
        <div v-if="!historyRows.length" class="hist-empty">暂无选点记录</div>
      </div>
    </section>
  </div>
</template>

<script setup>
import { computed, ref, watch } from 'vue'
import QRCode from 'qrcode'
import { state, act } from '../store'
import { fmtTime, fmtSpeed, fmtLoss, DCLabel } from '../format'
import ProbeFlow from '../components/ProbeFlow.vue'
import Sparkline from '../components/Sparkline.vue'

function latText(m) {
  return m && m.latencyMs > 0 ? m.latencyMs + ' ms' : '—'
}
function speedText(m) {
  return (m && (m.speedText || fmtSpeed(m.speedBps))) || '—'
}

// 当前运行节点的 vless:// 分享链接生成二维码，手机 v2rayNG 直接扫码导入。
const qrDataURL = ref('')
let qrSeq = 0
async function renderQR(link) {
  const seq = ++qrSeq
  if (!link) {
    qrDataURL.value = ''
    return
  }
  try {
    const url = await QRCode.toDataURL(link, {
      errorCorrectionLevel: 'M',
      margin: 2,
      width: 256,
      color: { dark: '#111827', light: '#ffffff' },
    })
    if (seq === qrSeq) qrDataURL.value = url
  } catch (e) {
    if (seq === qrSeq) qrDataURL.value = ''
  }
}
watch(() => state.currentLink, renderQR, { immediate: true })

const interval = computed(() => state.cfg.selectIntervalMin || 10)

const statusNote = computed(() => {
  if (state.running) return state.stage || ''
  const t = state.lastRun && state.lastRun.time
  if (t && !String(t).startsWith('0001')) return '上次选点 ' + fmtTime(t)
  return '尚未选点'
})

const HIST_DISPLAY_LIMIT = 10

const historyRows = computed(() => {
  const hist = (state.history || []).slice(-HIST_DISPLAY_LIMIT)
  const rows = []
  const never = !state.lastRun || !state.lastRun.time || String(state.lastRun.time).startsWith('0001')

  if (state.running) {
    rows.push({ kind: 'running', t: fmtTime(state.nextRun) || '待执行', m: state.stage || '选点中' })
  } else if (never) {
    rows.push({ kind: 'pending', t: '待执行', m: '即将开始' })
  } else {
    rows.push({ kind: 'pending', t: fmtTime(state.nextRun) || state.nextRun || '', m: '下次选点' })
  }

  for (let i = hist.length - 1; i >= 0; i--) {
    const h = hist[i]
    const m = h.metrics || {}
    const secs = Math.round(h.durationSec || 0)
    const lat = m.latencyMs > 0 ? m.latencyMs + 'ms' : '—'
    const loss = fmtLoss(m)
    const spd = m.speedText || '—'
    const dc = h.decision ? { cls: h.decision, text: DCLabel[h.decision] || h.decision } : null
    let body
    if (h.error) {
      body = '耗时 ' + secs + ' 秒，失败：' + h.error
    } else {
      const fullWinner = h.winner || '已完成'
      const nameOnly = fullWinner.split('（')[0]
      const addr = m.addr || ''
      body = '耗时 ' + secs + ' 秒，' + nameOnly + (addr ? '（' + addr + '）' : '')
    }
    rows.push({ kind: 'hist', t: fmtTime(h.time), dc, m: body, lat, loss, spd, err: !!h.error })
  }
  return rows
})

const historyStat = computed(() => {
  const n = state.history.length
  const head = n > HIST_DISPLAY_LIMIT
    ? '最近 ' + HIST_DISPLAY_LIMIT + ' 条（共 ' + n + ' 条）'
    : '共 ' + n + ' 条'
  return head + ' · 完整记录见 logs/xpilot-select.log'
})

function rowClass(row) {
  return {
    pending: row.kind === 'pending' || row.kind === 'running',
    running: row.kind === 'running',
    err: row.err,
  }
}
</script>
