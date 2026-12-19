<template>
  <div class="app-shell">
    <header class="topbar">
      <div class="brand">
        <div class="brand-mark">xp</div>
        <div class="brand-text">
          <b>xpilot</b>
          <span>代理管家</span>
        </div>
        <span class="ptag">端口 10808</span>
      </div>
      <div class="links">
        <button class="hbtn" title="刷新 PAC 规则" @click="act('/api/pac-refresh')">
          <svg viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="M13 8a5 5 0 1 1-1.5-3.6"/><path d="M13 2.5v3h-3"/></svg>
          <span>刷新 PAC</span>
        </button>
        <button class="hbtn" title="打开系统代理注册表项" @click="act('/api/open-regedit')">
          <svg viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><rect x="2" y="3" width="12" height="10" rx="1.6"/><path d="M2 6h12"/></svg>
          <span>注册表</span>
        </button>
      </div>
    </header>

    <div class="layout">
      <aside class="sidebar" aria-label="控制台菜单">
        <nav ref="menuEl" class="menu">
          <button
            v-for="p in pages"
            :key="p.key"
            type="button"
            class="tabbtn"
            :data-page="p.key"
            :class="{ active: current === p.key }"
            :aria-current="current === p.key ? 'page' : undefined"
            @click="go(p.key)"
          >
            <span class="nav-ico" v-html="p.icon"></span>
            <span class="nav-label">{{ p.title }}</span>
          </button>
        </nav>
      </aside>

      <main class="main">
        <div id="offlineBar" :class="{ show: state.offline }">
          <span class="dot"></span>
          <span>{{ state.offlineReason || '连不上后端' }}</span>
          <button @click="refresh">重试</button>
        </div>
        <component :is="activePage.component" v-bind="activePage.props || {}" />
      </main>
    </div>
  </div>
</template>

<script setup>
import { computed, nextTick, onMounted, ref } from 'vue'
import { state, refresh, startEvents, act } from './store'
import StatusPage from './pages/StatusPage.vue'
import ReportPage from './pages/ReportPage.vue'
import ConfigPage from './pages/ConfigPage.vue'
import RoutePage from './pages/RoutePage.vue'
import LogPage from './pages/LogPage.vue'
import PacPage from './pages/PacPage.vue'
import FilePage from './pages/FilePage.vue'

const ICON = {
  status: '<svg viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="M1.5 8h3l2-4 3 8 2-4h3"/></svg>',
  cfg: '<svg viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="M2 4h7M12.5 4H14M2 12h1.5M7 12h7"/><circle cx="10.5" cy="4" r="1.8"/><circle cx="5" cy="12" r="1.8"/></svg>',
  route: '<svg viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><circle cx="4" cy="4" r="1.7"/><circle cx="4" cy="12" r="1.7"/><circle cx="12" cy="8" r="1.7"/><path d="M5.5 4.8l5 2.4M5.5 11.2l5-2.4"/></svg>',
  log: '<svg viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="M5.5 4h8M5.5 8h8M5.5 12h8"/><circle cx="2.4" cy="4" r=".7" fill="currentColor" stroke="none"/><circle cx="2.4" cy="8" r=".7" fill="currentColor" stroke="none"/><circle cx="2.4" cy="12" r=".7" fill="currentColor" stroke="none"/></svg>',
  pac: '<svg viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><circle cx="8" cy="8" r="6"/><path d="M2 8h12M8 2c2.4 2.4 2.4 9.6 0 12M8 2c-2.4 2.4-2.4 9.6 0 12"/></svg>',
  xray: '<svg viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="M4 2.5h5.5L12.5 5v8.5H4z"/><path d="M9.5 2.5V5h3"/></svg>',
  xpilot: '<svg viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="M5.5 2.5c-1.3 0-1.7.7-1.7 1.7v2c0 .9-.5 1.5-1.3 1.8.8.3 1.3.9 1.3 1.8v2c0 1 .4 1.7 1.7 1.7"/><path d="M10.5 2.5c1.3 0 1.7.7 1.7 1.7v2c0 .9.5 1.5 1.3 1.8-.8.3-1.3.9-1.3 1.8v2c0 1-.4 1.7-1.7 1.7"/></svg>',
  report: '<svg viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="M3 13V8M6.5 13V3M10 13V6M13 13v-3"/></svg>',
}

const pages = [
  { key: 'status', tab: 'tab-status', title: '运行状态', sub: '当前节点与选点历史', component: StatusPage, icon: ICON.status },
  { key: 'report', tab: 'tab-report', title: '选点报告', sub: '最近一次选点的详细数据', component: ReportPage, icon: ICON.report },
  { key: 'cfg', tab: 'tab-cfg', title: '参数设置', sub: '保存后下一次选点生效', component: ConfigPage, icon: ICON.cfg },
  { key: 'route', tab: 'tab-route', title: '路由规则', sub: 'PAC 与 xray 两级分流', component: RoutePage, icon: ICON.route },
  { key: 'log', tab: 'tab-log', title: '访问日志', sub: '实时访问记录', component: LogPage, icon: ICON.log },
  { key: 'pac', tab: 'tab-pac', title: 'PAC 规则', sub: '域名列表', component: PacPage, icon: ICON.pac },
  {
    key: 'xray',
    tab: 'tab-xray',
    title: 'xray 配置',
    sub: '当前运行配置',
    component: FilePage,
    icon: ICON.xray,
    props: { file: 'xray', title: 'xray 运行配置（config.json）', note: '由 xpilot 在每次选点落地时自动生成，对应当前节点的启动配置。' },
  },
  {
    key: 'xpilot',
    tab: 'tab-xpilot',
    title: 'xpilot 参数',
    sub: '配置文件内容',
    component: FilePage,
    icon: ICON.xpilot,
    props: { file: 'xpilot', title: 'xpilot 参数（xpilot.json）', note: '即“参数设置”页保存的内容，改参数请在参数页操作。' },
  },
]

function initialPage() {
  const q = new URLSearchParams(location.search).get('tab')
  const p = pages.find(x => x.tab === q || x.key === q)
  return p ? p.key : 'status'
}
const current = ref(initialPage())
const activePage = computed(() => pages.find(p => p.key === current.value) || pages[0])
const menuEl = ref(null)

function go(key) {
  current.value = key
  const p = pages.find(x => x.key === key)
  if (p) {
    const url = new URL(location.href)
    url.searchParams.set('tab', p.tab)
    history.replaceState(null, '', url)
  }
  // 窄屏菜单横向滚动时，把当前项滚到可见区域中间。
  nextTick(() => {
    if (window.matchMedia && window.matchMedia('(max-width:900px)').matches) {
      const btn = menuEl.value && menuEl.value.querySelector('.tabbtn.active')
      if (btn) btn.scrollIntoView({ block: 'nearest', inline: 'center' })
    }
  })
}

onMounted(() => {
  startEvents()
})
</script>
