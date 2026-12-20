// 控制台共享状态与 HTTP 访问层。
// 桌面窗口（Wails 资产处理器的内部地址）提供页面与 /api；
// 状态与日志更新通过 Wails 原生事件推送（@wailsio/runtime 的 Events.On），不再轮询/SSE。

import { reactive } from 'vue'
import { Events } from '@wailsio/runtime'

export const state = reactive({
  loaded: false,
  cfg: {},
  configError: '',
  defaults: {},
  running: false,
  stage: '',
  lastRun: null,
  history: [],
  historyLimit: 30,
  pacURL: '',
  lanPacURLs: [],
  nextRun: '',
  currentAddr: '',
  current: null,
  currentLink: '',
  offline: false,
  offlineReason: '',
  // PAC 页按需重新加载：标题栏「刷新 PAC」成功后自增，已挂载的 PAC 页据此重新拉取文件。
  pacVersion: 0,
})

let refreshing = false
let eventsStarted = false

export async function refresh() {
  if (refreshing) return
  refreshing = true
  try {
    let s
    try {
      const resp = await fetch('/api/config', { cache: 'no-store' })
      if (!resp.ok) throw new Error('HTTP ' + resp.status)
      s = await resp.json()
    } catch (e) {
      setOffline(true, e && e.name === 'TypeError' ? '连不上后端，进程可能已退出' : '后端响应异常：' + e.message)
      return
    }
    setOffline(false)
    state.loaded = true
    state.configError = s.configError || ''
    // 配置没变时不替换对象：避免轮询触发参数表单的 watch，把用户正在输入的内容覆盖掉。
    if (JSON.stringify(state.cfg) !== JSON.stringify(s.cfg || {})) state.cfg = s.cfg || {}
    if (JSON.stringify(state.defaults) !== JSON.stringify(s.defaults || {})) state.defaults = s.defaults || {}
    state.running = !!s.running
    state.stage = s.stage || ''
    state.lastRun = s.lastRun || null
    state.history = s.history || []
    state.historyLimit = s.historyLimit || 0
    state.pacURL = s.pacURL || ''
    state.lanPacURLs = s.lanPacURLs || []
    state.nextRun = s.nextRun || ''
    state.currentAddr = s.currentAddr || ''
    state.current = s.current || null
    state.currentLink = s.currentLink || ''
  } finally {
    refreshing = false
  }
}

function setOffline(v, reason) {
  state.offline = v
  if (v) state.offlineReason = reason || '连不上后端'
}

// startEvents 注册 Wails 原生事件：选点阶段实时更新，完成后拉取一次完整状态。
export function startEvents() {
  if (eventsStarted) return
  eventsStarted = true
  refresh()
  Events.On('xpilot:event', (ev) => {
    const m = ev && ev.data
    if (!m) return
    if (m.type === 'stage') {
      state.running = true
      state.stage = m.text || ''
    } else if (m.type === 'done') {
      refresh()
    }
  })
  // 窗口重新显示/获得焦点时校准一次状态，防止窗口隐藏期间错过的事件造成界面滞后。
  document.addEventListener('visibilitychange', () => {
    if (!document.hidden) refresh()
  })
  window.addEventListener('focus', refresh)
}

export async function post(url, body) {
  const resp = await fetch(url, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body || {}),
  })
  if (!resp.ok) throw new Error('HTTP ' + resp.status)
  return resp.json()
}

export async function act(url) {
  let r
  try {
    r = await post(url)
  } catch (e) {
    setOffline(true, '操作失败：' + e.message)
    alert('操作失败：' + e.message)
    return
  }
  if (!r.ok) {
    alert('操作失败：' + r.error)
    return
  }
  if (url === '/api/pac-refresh') {
    alert('PAC 已刷新，浏览器将重新拉取规则：\n' + r.url)
    state.pacVersion++
  }
  await refresh()
}

export async function saveConfig(body) {
  return post('/api/config', body)
}

export async function loadFile(name, format = '') {
  const query = new URLSearchParams({ name })
  if (format) query.set('format', format)
  const resp = await fetch('/api/file?' + query, { cache: 'no-store' })
  if (!resp.ok) throw new Error('HTTP ' + resp.status)
  return resp.json()
}
