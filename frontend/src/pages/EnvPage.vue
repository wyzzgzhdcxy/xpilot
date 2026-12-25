<template>
  <div class="filecard envcard">
    <div class="fhead">
      <b>当前用户代理环境变量</b>
      <span class="fpath">HKCU\Environment（User 作用域）</span>
      <span class="pachit" :class="{ 'env-off': !env.configured }">{{ statusText }}</span>
    </div>

    <div class="env-actions">
      <button class="env-add" :disabled="!!busy" @click="run('add')">
        {{ busy === 'add' ? '添加中…' : '添加环境变量' }}
      </button>
      <button class="env-del" :disabled="!!busy" @click="run('delete')">
        {{ busy === 'delete' ? '删除中…' : '删掉环境变量' }}
      </button>
      <span v-if="message" :class="{ error: failed }">{{ message }}</span>
      <span v-else class="env-target">目标地址：<code>{{ target }}</code></span>
    </div>

    <table class="env-tbl">
      <thead>
        <tr><th>变量名</th><th>当前值</th><th>状态</th></tr>
      </thead>
      <tbody>
        <tr v-for="row in rows" :key="row.name">
          <td class="k"><code>{{ row.name }}</code></td>
          <td class="env-val" :class="{ 'env-empty': !row.value }">{{ row.value || '（未设置）' }}</td>
          <td>
            <span class="badge" :class="row.value === target ? 'b-ok' : (row.value ? 'b-cand' : 'b-gray')">
              {{ row.value === target ? '已指向 xpilot' : (row.value ? '已设置（非 xpilot）' : '未设置') }}
            </span>
          </td>
        </tr>
      </tbody>
    </table>

    <p class="note">
      「添加环境变量」将当前用户的 <code>HTTP_PROXY</code> 与 <code>HTTPS_PROXY</code> 设为
      <code>{{ target }}</code>；「删掉环境变量」删除这两个变量。仅修改当前用户环境变量，
      重新打开相关应用后生效，已运行的程序可能仍沿用原来的环境变量。
    </p>
  </div>
</template>

<script setup>
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { post } from '../store'

const DEFAULT_TARGET = 'http://127.0.0.1:10808'
const env = ref({ httpProxy: '', httpsProxy: '', target: DEFAULT_TARGET, configured: false })
const loading = ref(true)
const busy = ref('')
const message = ref('')
const failed = ref(false)

const target = computed(() => env.value.target || DEFAULT_TARGET)
const statusText = computed(() => loading.value ? '读取中…' : (env.value.configured ? '已配置' : '未配置'))
const rows = computed(() => [
  { name: 'HTTP_PROXY', value: env.value.httpProxy || '' },
  { name: 'HTTPS_PROXY', value: env.value.httpsProxy || '' },
])

async function load() {
  try {
    const resp = await fetch('/api/env', { cache: 'no-store' })
    if (!resp.ok) throw new Error('HTTP ' + resp.status)
    const r = await resp.json()
    if (!r.ok) throw new Error(r.error || '读取失败')
    if (r.env) env.value = r.env
  } catch (e) {
    message.value = '读取失败：' + e.message
    failed.value = true
  } finally {
    loading.value = false
  }
}

async function run(action) {
  if (busy.value) return
  busy.value = action
  message.value = ''
  failed.value = false
  try {
    const r = await post('/api/env', { action })
    if (!r.ok) throw new Error(r.error || '操作失败')
    if (r.env) env.value = r.env
    message.value = r.message || (action === 'add' ? '已添加环境变量' : '已删除环境变量')
  } catch (e) {
    message.value = e.message
    failed.value = true
  } finally {
    busy.value = ''
  }
}

onMounted(() => {
  load()
  window.addEventListener('focus', load)
})
onUnmounted(() => window.removeEventListener('focus', load))
</script>
