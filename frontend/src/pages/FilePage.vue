<template>
  <div class="filecard">
    <div class="fhead"><b>{{ title }}</b><span class="fpath">{{ path }}</span></div>
    <pre class="pacsrc">{{ content }}</pre>
    <p class="note">{{ note }}</p>
  </div>
</template>

<script setup>
import { onMounted, ref, watch } from 'vue'
import { loadFile } from '../store'

const props = defineProps({
  file: { type: String, required: true },
  title: { type: String, required: true },
  note: { type: String, default: '' },
})
const content = ref('加载中…')
const path = ref('')

onMounted(load)
watch(() => props.file, load)

async function load() {
  content.value = '加载中…'
  try {
    const r = await loadFile(props.file)
    if (!r.ok) {
      content.value = r.error || '读取失败'
      return
    }
    path.value = r.path || ''
    let text = r.content || ''
    try { text = JSON.stringify(JSON.parse(text), null, 2) } catch (e) { /* 非 JSON 原样显示 */ }
    content.value = text
  } catch (e) {
    content.value = '读取失败：' + e.message
  }
}
</script>