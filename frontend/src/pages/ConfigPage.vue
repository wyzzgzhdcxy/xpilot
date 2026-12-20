<template>
  <section class="panel">
    <div class="panel-head">
      <h2>参数</h2>
      <span class="panel-meta">默认值见字段下方，保存后下一次选点生效</span>
    </div>
    <p v-if="state.configError" role="alert">{{ state.configError }}</p>
    <form v-else-if="state.loaded" id="cfgForm" @submit.prevent="save" @input="dirty = true">
      <div v-for="fd in FIELDS" :key="fd.k" class="fld" :class="{ fw: fd.fw }">
        <label :for="fd.k">{{ fd.l }}</label>
        <textarea v-if="fd.t === 'textarea'" :id="fd.k" v-model="form[fd.k]" rows="3"></textarea>
        <input v-else-if="fd.t === 'checkbox'" :id="fd.k" v-model="form[fd.k]" type="checkbox" />
        <select v-else-if="fd.t === 'select'" :id="fd.k" v-model="form[fd.k]">
          <option v-for="opt in fd.options" :key="opt.value" :value="opt.value">{{ opt.label }}</option>
        </select>
        <input v-else :id="fd.k" v-model="form[fd.k]" type="text" />
        <div class="def">默认：{{ defaultFor(fd) }}{{ rangeText(fd) }}</div>
      </div>
      <div class="fld fw">
        <button type="submit" :disabled="saving">保存参数</button>
        <span class="cfg-msg">{{ msg }}</span>
      </div>
    </form>
  </section>
</template>

<script setup>
import { reactive, ref, watch } from 'vue'
import { state, saveConfig, refresh } from '../store'
import { defaultText } from '../format'

const FIELDS = [
  {
    k: 'proto', l: '协议过滤', t: 'select',
    options: [
      { value: 'vless', label: 'vless' },
      { value: 'all', label: '全部' },
    ],
  },
  {
    k: 'country',
    l: '限定国家',
    t: 'select',
    options: [
      { value: 'all', label: '全部' },
      { value: 'us', label: '美国' },
      { value: 'jp', label: '日本' },
    ],
  },
  { k: 'top', l: '下载实测候选数', n: 1, min: 1, max: 50 },
  { k: 'downloadSizeMB', l: '单节点下载上限 (MB)', n: 1, min: 1, max: 1024 },
  { k: 'downloadTimeoutSec', l: '单节点下载超时（秒）', n: 1, min: 5, max: 1800 },
  { k: 'maxLatencyMs', l: '延迟验证超时（毫秒）', n: 1, min: 100, max: 60000 },
  { k: 'selectIntervalMin', l: '自动选点间隔（分钟，到期先体检再决定）', n: 1, min: 5, max: 1440 },
  { k: 'probeLatencyFastMs', l: '快检延迟阈值（毫秒）', n: 1, min: 50, max: 2000 },
  { k: 'probeLossFast', l: '快检丢包阈值（0~1，越小越严）', f: 1, min: 0.001, max: 0.5, step: 0.001 },
  { k: 'probeLatencyFullMs', l: '全检延迟阈值（毫秒）', n: 1, min: 100, max: 5000 },
  { k: 'probeLossFull', l: '全检丢包阈值（0~1）', f: 1, min: 0.001, max: 1, step: 0.001 },
  { k: 'probeMinSpeedMbps', l: '全检最低下载速度（MB/s）', n: 1, min: 1, max: 1024 },
  { k: 'workers', l: 'TCP 测试并发数', n: 1, min: 1, max: 200 },
  { k: 'tcpTest', l: '启用 TCP 连通测试', t: 'checkbox' },
  { k: 'subscribeURLs', l: '订阅地址（每行一个）', t: 'textarea', fw: 1, list: 1 },
  { k: 'defaultNodeLink', l: '默认节点链接（兜底用）', t: 'textarea', fw: 1 },
  { k: 'serverURL', l: '下载测速地址（默认 GitHub）', fw: 1 },
  { k: 'latencyURL', l: '延迟探测地址（默认 GitHub）', fw: 1 },
  { k: 'lanPac', l: '允许局域网设备（手机/平板）使用 PAC 代理（仅开放 /pac，控制台仍限本机；改后需重启程序）', t: 'checkbox' },
  {
    k: 'webListen', l: '控制台监听地址（仅影响 PAC 服务，重启后生效）', t: 'select',
    options: [
      { value: '127.0.0.1', label: '仅本机' },
      { value: '0.0.0.0', label: '允许外网访问' },
    ],
  },
]

const form = reactive({})
const msg = ref('')
const saving = ref(false)
// dirty 表示用户已修改但尚未保存：轮询刷新不能覆盖正在编辑的内容。
const dirty = ref(false)

function defaultFor(fd) {
  if (fd.t === 'select') {
    const v = state.defaults[fd.k] || ''
    const opt = (fd.options || []).find(o => o.value === v)
    return opt ? opt.label : v
  }
  if (fd.k === 'probeMinSpeedMbps') {
    return defaultText((state.defaults.probeMinSpeedBps || 0) / (1024 * 1024))
  }
  return defaultText(state.defaults[fd.k])
}
function rangeText(fd) {
  if (!fd.n && !fd.f) return ''
  const min = fd.min !== undefined ? fd.min : '-∞'
  const max = fd.max !== undefined ? fd.max : '∞'
  return '　范围：' + min + ' ~ ' + max
}
function fill() {
  if (dirty.value) return
  const cfg = state.cfg || {}
  for (const fd of FIELDS) {
    let v = cfg[fd.k]
    if (fd.t === 'select' && !v) v = fd.options[0].value
    if (fd.k === 'probeMinSpeedMbps') v = (cfg.probeMinSpeedBps || 0) / (1024 * 1024)
    if (fd.t === 'checkbox') form[fd.k] = !!v
    else if (Array.isArray(v)) form[fd.k] = v.join('\n')
    else form[fd.k] = v === undefined || v === null ? '' : v
  }
}
watch(() => state.cfg, fill, { deep: true, immediate: true })
watch(() => state.loaded, fill)

function validate() {
  for (const fd of FIELDS) {
    if (!fd.n && !fd.f) continue
    const raw = String(form[fd.k] === undefined || form[fd.k] === null ? '' : form[fd.k]).trim()
    if (raw === '') return fd.l + '：不能为空'
    const num = Number(raw)
    if (!Number.isFinite(num)) return fd.l + '：必须是数字'
    if (fd.n && !Number.isInteger(num)) return fd.l + '：必须是整数'
    if (fd.min !== undefined && num < fd.min) return fd.l + '：不能小于 ' + fd.min
    if (fd.max !== undefined && num > fd.max) return fd.l + '：不能大于 ' + fd.max
  }
  return ''
}

async function save() {
  const err = validate()
  if (err) {
    msg.value = '参数不合法：' + err
    alert(msg.value)
    return
  }
  const body = {}
  for (const fd of FIELDS) {
    const v = form[fd.k]
    if (fd.t === 'checkbox') body[fd.k] = !!v
    else if (fd.f) body[fd.k] = parseFloat(v)
    else if (fd.n) body[fd.k] = parseInt(v, 10)
    else if (fd.t === 'textarea') {
      body[fd.k] = fd.list
        ? String(v || '').split('\n').map(x => x.trim()).filter(Boolean)
        : String(v || '').trim()
    } else body[fd.k] = String(v || '').trim()
  }
  if (body.probeMinSpeedMbps !== undefined) {
    body.probeMinSpeedBps = body.probeMinSpeedMbps * 1024 * 1024
    delete body.probeMinSpeedMbps
  }
  saving.value = true
  msg.value = ''
  try {
    const r = await saveConfig(body)
    if (r.ok) {
      msg.value = '保存成功，选点参数下次选点生效，监听与共享设置重启后生效'
      alert(msg.value)
      dirty.value = false
      await refresh()
      fill()
    } else {
      msg.value = '保存失败：' + r.error
      alert(msg.value)
    }
  } catch (e) {
    msg.value = '保存失败：' + e.message
    alert(msg.value)
  } finally {
    saving.value = false
  }
}
</script>
