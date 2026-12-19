// 控制台通用格式化与文本工具（纯函数，无 Vue 依赖）。

export function fmtTime(t) {
  if (!t || t.startsWith('0001')) return ''
  return String(t).replace('T', ' ').slice(0, 19)
}

export function fmtSpeed(bps) {
  if (!bps || bps <= 0) return '—'
  if (bps >= 1073741824) return (bps / 1073741824).toFixed(2) + ' GB/s'
  if (bps >= 1048576) return (bps / 1048576).toFixed(2) + ' MB/s'
  if (bps >= 1024) return (bps / 1024).toFixed(1) + ' KB/s'
  return Math.round(bps) + ' B/s'
}

export function fmtLoss(m) {
  if (!m || !(m.latencyMs > 0) || typeof m.packetLoss !== 'number') return '—'
  return Math.round(m.packetLoss * 100) + '%'
}

export const DCLabel = {
  fast: '⚡快检',
  full: '✓全检',
  select: '选点',
  fail: '⚠失败',
  trigger: '⚠触发',
}

export function esc(s) {
  return String(s)
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
}

export function defaultText(v) {
  if (v === undefined || v === null) return ''
  return Array.isArray(v) ? v.join(' , ') : String(v)
}