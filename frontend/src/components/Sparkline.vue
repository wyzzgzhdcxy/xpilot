<template>
  <div v-if="hasData" class="spark">
    <div class="cap">
      <span style="color:#2563eb">●</span> 延迟:{{ latCap }}
      ｜
      <span style="color:#dc2626">●</span> 下载:{{ spdCap }}
    </div>
    <svg viewBox="0 0 320 56" preserveAspectRatio="none">
      <path v-if="latArea" :d="latArea" fill="rgba(37,99,235,.12)" />
      <path v-if="latLine" :d="latLine" fill="none" stroke="#2563eb" stroke-width="1.6" />
      <path v-if="spdLine" :d="spdLine" fill="none" stroke="#dc2626" stroke-width="1.6" />
      <circle v-for="(p, i) in latDots" :key="'l' + i" :cx="p.x" :cy="p.y" :r="p.r" fill="#2563eb" />
      <circle v-for="(p, i) in spdDots" :key="'s' + i" :cx="p.x" :cy="p.y" :r="p.r" fill="#dc2626" />
    </svg>
  </div>
</template>

<script setup>
import { computed } from 'vue'
import { fmtSpeed } from '../format'

const props = defineProps({ history: { type: Array, default: () => [] } })

const latPts = computed(() => props.history
  .filter(h => h.metrics && h.metrics.latencyMs > 0)
  .map(h => h.metrics.latencyMs)
  .slice(-30))
const spdPts = computed(() => props.history
  .filter(h => h.metrics && h.metrics.speedBps > 0)
  .map(h => h.metrics.speedBps)
  .slice(-30))
const hasData = computed(() => latPts.value.length >= 2 || spdPts.value.length >= 2)

const W = 320
const H = 56
const PAD = 4

const geometry = computed(() => {
  const lat = latPts.value
  const spd = spdPts.value
  const N = Math.max(lat.length, spd.length)
  if (!N) return null
  const latMin = lat.length ? Math.min(...lat) : 0
  const latMax = lat.length ? Math.max(...lat) : 1
  const spdMin = spd.length ? Math.min(...spd) : 0
  const spdMax = spd.length ? Math.max(...spd) : 1
  const latSpan = latMax - latMin || 1
  const spdSpan = spdMax - spdMin || 1
  const X = i => PAD + i * (W - 2 * PAD) / Math.max(1, N - 1)
  const Ylat = v => H - PAD - (v - latMin) * (H - 2 * PAD) / latSpan
  const Yspd = v => H - PAD - (v - spdMin) * (H - 2 * PAD) / spdSpan

  const line = (pts, Y) => pts.map((v, i) => (i ? ' L' : 'M') + X(i).toFixed(1) + ' ' + Y(v).toFixed(1)).join('')
  const latLine = lat.length >= 2 ? line(lat, Ylat) : ''
  const latArea = latLine
    ? latLine + ' L' + X(lat.length - 1).toFixed(1) + ' ' + H + ' L' + X(0).toFixed(1) + ' ' + H + ' Z'
    : ''
  const spdLine = spd.length >= 2 ? line(spd, Yspd) : ''
  const dots = (pts, Y) => pts
    .map((v, i) => ({ x: X(i).toFixed(1), y: Y(v).toFixed(1), r: i === pts.length - 1 ? 3 : 2, show: i === pts.length - 1 || pts.length <= 12 || i % 5 === 0 }))
    .filter(p => p.show)
  return {
    latLine,
    latArea,
    spdLine,
    latDots: dots(lat, Ylat),
    spdDots: dots(spd, Yspd),
  }
})

const latLine = computed(() => geometry.value?.latLine || '')
const latArea = computed(() => geometry.value?.latArea || '')
const spdLine = computed(() => geometry.value?.spdLine || '')
const latDots = computed(() => geometry.value?.latDots || [])
const spdDots = computed(() => geometry.value?.spdDots || [])

function caption(pts, fmt) {
  if (pts.length < 2) return '—'
  const diff = pts[pts.length - 1] - pts[0]
  const arrow = diff === 0 ? '持平' : (diff > 0 ? '↑ ' + fmt(diff) : '↓ ' + fmt(-diff))
  const mn = fmt(Math.round(Math.min(...pts)))
  const mx = fmt(Math.round(Math.max(...pts)))
  return pts.length + '次 · ' + arrow + ' · ' + mn + '~' + mx
}
const latCap = computed(() => caption(latPts.value, v => v + ' ms'))
const spdCap = computed(() => caption(spdPts.value, v => fmtSpeed(v)))
</script>