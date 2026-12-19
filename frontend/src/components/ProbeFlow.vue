<template>
  <div class="probe-flow">
    <div class="pf-row">
      <span class="step">快检</span>
      <span class="cond">延迟 &lt; {{ fastL }}ms</span>
      <span class="cond">丢包 &lt; {{ fastPText }}%</span>
      <span class="ok fast">通过则跳过本轮</span>
    </div>
    <div class="pf-row">
      <span class="step">全检</span>
      <span class="cond">延迟 &lt; {{ fullL }}ms</span>
      <span class="cond">丢包 ≤ {{ fullPText }}%</span>
      <span class="cond">速度 ≥ {{ speedText }} MB/s</span>
      <span class="ok full">通过则跳过本轮</span>
    </div>
    <div class="pf-row">
      <span class="step">完整选点</span>
      <span class="muted">未达标或体检失败时触发：并发测延迟与丢包 → 取延迟 top {{ top }} 串行测速 → 选最快（80% 粘性保当前节点）</span>
    </div>
  </div>
</template>

<script setup>
import { computed } from 'vue'

const props = defineProps({ cfg: { type: Object, default: () => ({}) } })

const fastL = computed(() => props.cfg.probeLatencyFastMs != null ? props.cfg.probeLatencyFastMs : 200)
const fastPText = computed(() => {
  const p = (props.cfg.probeLossFast != null ? props.cfg.probeLossFast : 0.01) * 100
  return p < 1 ? p.toFixed(1) : p.toFixed(0)
})
const fullL = computed(() => props.cfg.probeLatencyFullMs != null ? props.cfg.probeLatencyFullMs : 400)
const fullPText = computed(() => {
  const p = (props.cfg.probeLossFull != null ? props.cfg.probeLossFull : 0.05) * 100
  return p < 1 ? p.toFixed(1) : p.toFixed(0)
})
const speedText = computed(() => {
  const bps = props.cfg.probeMinSpeedBps != null ? props.cfg.probeMinSpeedBps : 5 * 1024 * 1024
  const mb = bps / 1024 / 1024
  return mb >= 1 ? mb.toFixed(0) : mb.toFixed(1)
})
const top = computed(() => props.cfg.top != null ? props.cfg.top : 5)
</script>
