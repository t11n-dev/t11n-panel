<script setup lang="ts">
import { nextTick, onActivated, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { NButton, NDropdown, NTooltip, NPopover, NInput } from 'naive-ui'
import { Plus, X, Maximize2, Minimize2, Type, Zap, SquareTerminal, RotateCw, ClipboardPaste, Eraser } from 'lucide-vue-next'
import { Terminal as XTerm } from '@xterm/xterm'
import { FitAddon } from '@xterm/addon-fit'
import { WebLinksAddon } from '@xterm/addon-web-links'
import '@xterm/xterm/css/xterm.css'
import { t } from '../i18n'

defineOptions({ name: 'Terminal' })

interface Tab { id: number; title: string; cwd: string; term: XTerm; fit: FitAddon; ws: WebSocket | null; el: HTMLElement | null; alive: boolean }

const route = useRoute()
const tabs = reactive<Tab[]>([])
const active = ref(0)
const full = ref(false)
const fontSize = ref(Number(localStorage.getItem('t11n.term.font')) || 14)
const host = ref<HTMLElement>()
let seq = 0

const theme = {
  background: '#0a0c10', foreground: '#d6deeb', cursor: '#a5b4fc', cursorAccent: '#0a0c10', selectionBackground: '#6366f155',
  black: '#1e2230', red: '#f87171', green: '#34d399', yellow: '#fbbf24', blue: '#818cf8', magenta: '#c084fc', cyan: '#22d3ee', white: '#e2e8f0',
  brightBlack: '#4b5468', brightRed: '#fca5a5', brightGreen: '#6ee7b7', brightYellow: '#fde68a', brightBlue: '#a5b4fc', brightMagenta: '#d8b4fe', brightCyan: '#67e8f9', brightWhite: '#ffffff',
}

const enc = new TextEncoder()
const b64 = (s: string) => {
  const bytes = enc.encode(s)
  let bin = ''
  for (let i = 0; i < bytes.length; i += 0x8000) bin += String.fromCharCode(...bytes.subarray(i, i + 0x8000))
  return btoa(bin)
}
const unb64 = (s: string) => Uint8Array.from(atob(s), (c) => c.charCodeAt(0))

function connect(tab: Tab) {
  const { cols, rows } = tab.term
  const proto = location.protocol === 'https:' ? 'wss' : 'ws'
  const q = new URLSearchParams({ cols: String(cols), rows: String(rows) })
  if (tab.cwd) q.set('cwd', tab.cwd)
  const ws = new WebSocket(`${proto}://${location.host}/api/terminal/ws?${q}`)
  tab.ws = ws
  tab.alive = true
  ws.onmessage = (ev) => {
    const m = JSON.parse(ev.data as string)
    if (m.type === 'data') tab.term.write(unb64(m.data))
    else if (m.type === 'exit') {
      tab.alive = false
      tab.term.write(`\r\n\x1b[90m[${t('term.exited', { code: m.code ?? 0 })}]\x1b[0m\r\n`)
    }
  }
  ws.onclose = () => {
    if (tab.alive) tab.term.write(`\r\n\x1b[33m[${t('term.disconnected')}]\x1b[0m\r\n`)
    tab.alive = false
  }
}
function send(tab: Tab, data: string) {
  if (tab.ws?.readyState === WebSocket.OPEN) tab.ws.send(JSON.stringify({ type: 'data', data: b64(data) }))
}

async function addTab(cwd = '') {
  const term = new XTerm({
    fontFamily: "'JetBrains Mono Variable', 'JetBrains Mono', ui-monospace, Menlo, monospace",
    fontSize: fontSize.value, lineHeight: 1.2, cursorBlink: true, cursorStyle: 'bar', allowProposedApi: true, scrollback: 5000, theme,
  })
  const fit = new FitAddon()
  term.loadAddon(fit)
  term.loadAddon(new WebLinksAddon())
  const id = ++seq
  const tab = reactive<Tab>({ id, title: `bash #${id}`, cwd, term, fit, ws: null, el: null, alive: false }) as Tab
  tabs.push(tab)
  active.value = id
  await nextTick()
  const el = host.value?.querySelector<HTMLElement>(`[data-term="${id}"]`)
  if (!el) return
  tab.el = el
  term.open(el)
  fit.fit()
  term.onData((d) => send(tab, d))
  term.onResize(({ cols, rows }) => tab.ws?.readyState === WebSocket.OPEN && tab.ws.send(JSON.stringify({ type: 'resize', cols, rows })))
  term.onTitleChange((title) => (tab.title = title.replace(/^.*?@/, '').slice(0, 40) || tab.title))
  term.attachCustomKeyEventHandler((e) => {
    // Ctrl+Shift+C / V copy & paste like desktop terminals.
    if (e.type === 'keydown' && e.ctrlKey && e.shiftKey && e.code === 'KeyC') {
      navigator.clipboard?.writeText(term.getSelection())
      return false
    }
    if (e.type === 'keydown' && e.ctrlKey && e.shiftKey && e.code === 'KeyV') {
      navigator.clipboard?.readText().then((txt) => send(tab, txt))
      return false
    }
    return true
  })
  connect(tab)
  term.focus()
}

function closeTab(id: number) {
  const i = tabs.findIndex((x) => x.id === id)
  if (i < 0) return
  const tab = tabs[i]!
  tab.alive = false
  tab.ws?.close()
  tab.term.dispose()
  tabs.splice(i, 1)
  if (active.value === id) active.value = tabs[Math.max(0, i - 1)]?.id ?? 0
  if (!tabs.length) addTab()
}
function reconnect(tab: Tab) {
  tab.ws?.close()
  tab.term.reset()
  connect(tab)
  tab.term.focus()
}
const cur = () => tabs.find((x) => x.id === active.value)

function refit() {
  const tab = cur()
  if (tab?.el?.offsetParent) {
    tab.fit.fit()
    tab.term.focus()
  }
}
watch(active, () => nextTick(refit))
watch(full, () => nextTick(refit))
watch(fontSize, (s) => {
  localStorage.setItem('t11n.term.font', String(s))
  tabs.forEach((x) => (x.term.options.fontSize = s))
  nextTick(refit)
})

let ro: ResizeObserver | null = null
onMounted(() => {
  addTab(String(route.query.cwd ?? ''))
  ro = new ResizeObserver(() => refit())
  if (host.value) ro.observe(host.value)
})
onActivated(() => {
  if (route.query.cwd) {
    const cwd = String(route.query.cwd)
    if (!tabs.some((x) => x.cwd === cwd && x.alive)) addTab(cwd)
  }
  nextTick(refit)
})
onBeforeUnmount(() => {
  ro?.disconnect()
  tabs.forEach((x) => {
    x.alive = false
    x.ws?.close()
    x.term.dispose()
  })
})

// --- quick commands ---------------------------------------------------------------------
const snippets = [
  { label: 'htop', cmd: 'htop' },
  { label: t('term.snip.disk'), cmd: 'df -h' },
  { label: t('term.snip.mem'), cmd: 'free -h' },
  { label: t('term.snip.ports'), cmd: 'ss -tulpn' },
  { label: t('term.snip.services'), cmd: 'systemctl list-units --type=service --state=running' },
  { label: t('term.snip.failed'), cmd: 'systemctl --failed' },
  { label: t('term.snip.logs'), cmd: 'journalctl -n 100 --no-pager' },
  { label: t('term.snip.big'), cmd: 'du -xh / 2>/dev/null | sort -rh | head -20' },
  { label: t('term.snip.update'), cmd: 'apt update && apt list --upgradable' },
]
function runSnippet(cmd: string) {
  const tab = cur()
  if (tab) {
    send(tab, cmd + '\r')
    tab.term.focus()
  }
}
const custom = ref('')
async function pasteClipboard() {
  const tab = cur()
  const txt = await navigator.clipboard?.readText().catch(() => '')
  if (tab && txt) send(tab, txt)
}
</script>

<template>
  <div class="term-page" :class="{ full }">
    <div class="term-shell">
      <div class="bar">
        <div class="tabs">
          <div v-for="x in tabs" :key="x.id" class="tab" :class="{ on: x.id === active }" @click="active = x.id" @auxclick.middle="closeTab(x.id)">
            <span class="led" :class="{ off: !x.alive }" />
            <SquareTerminal :size="14" />
            <span class="truncate">{{ x.title }}</span>
            <X :size="13" class="close" @click.stop="closeTab(x.id)" />
          </div>
          <n-tooltip>
            <template #trigger><button class="tab-add" @click="addTab()"><Plus :size="15" /></button></template>
            {{ t('term.newTab') }}
          </n-tooltip>
        </div>
        <div class="tools">
          <n-dropdown :options="snippets.map((s) => ({ key: s.cmd, label: s.label }))" @select="runSnippet">
            <n-button size="small" quaternary class="tb"><Zap :size="15" style="margin-right: 6px" />{{ t('term.quick') }}</n-button>
          </n-dropdown>
          <n-popover trigger="click" placement="bottom-end">
            <template #trigger><n-button size="small" quaternary class="tb"><Type :size="15" /></n-button></template>
            <div class="row">
              <n-button size="small" @click="fontSize = Math.max(10, fontSize - 1)">A−</n-button>
              <span class="mono" style="width: 32px; text-align: center">{{ fontSize }}</span>
              <n-button size="small" @click="fontSize = Math.min(24, fontSize + 1)">A+</n-button>
            </div>
          </n-popover>
          <n-tooltip>
            <template #trigger><n-button size="small" quaternary class="tb" @click="pasteClipboard"><ClipboardPaste :size="15" /></n-button></template>
            {{ t('term.paste') }}
          </n-tooltip>
          <n-tooltip>
            <template #trigger><n-button size="small" quaternary class="tb" @click="cur()?.term.clear()"><Eraser :size="15" /></n-button></template>
            {{ t('term.clear') }}
          </n-tooltip>
          <n-tooltip>
            <template #trigger><n-button size="small" quaternary class="tb" @click="cur() && reconnect(cur()!)"><RotateCw :size="15" /></n-button></template>
            {{ t('term.reconnect') }}
          </n-tooltip>
          <n-tooltip>
            <template #trigger>
              <n-button size="small" quaternary class="tb" @click="full = !full"><component :is="full ? Minimize2 : Maximize2" :size="15" /></n-button>
            </template>
            {{ t('term.fullscreen') }}
          </n-tooltip>
        </div>
      </div>
      <div ref="host" class="screens">
        <div v-for="x in tabs" v-show="x.id === active" :key="x.id" :data-term="x.id" class="screen" />
      </div>
      <div class="foot">
        <n-input v-model:value="custom" size="small" class="mono cmd" :placeholder="t('term.sendLine')" @keyup.enter="custom && runSnippet(custom); custom = ''" />
        <span class="muted small hint">{{ t('term.hint') }}</span>
      </div>
    </div>
  </div>
</template>

<style scoped>
.term-page {
  padding: 18px 24px 24px;
  height: calc(100vh - 56px);
  box-sizing: border-box;
}
.term-page.full {
  position: fixed;
  inset: 0;
  z-index: 100;
  padding: 0;
  height: 100vh;
  background: #0a0c10;
}
.term-shell {
  height: 100%;
  display: flex;
  flex-direction: column;
  background: #0a0c10;
  border: 1px solid var(--border);
  border-radius: 14px;
  overflow: hidden;
  box-shadow: 0 20px 50px -30px rgba(0, 0, 0, 0.6);
}
.full .term-shell {
  border-radius: 0;
  border: none;
}
.bar {
  display: flex;
  align-items: center;
  gap: 8px;
  background: #0e1117;
  border-bottom: 1px solid #1c212c;
  padding: 6px 8px 0;
}
.tabs {
  flex: 1;
  display: flex;
  align-items: flex-end;
  gap: 2px;
  overflow-x: auto;
  min-width: 0;
}
.tab {
  display: flex;
  align-items: center;
  gap: 8px;
  max-width: 220px;
  padding: 8px 12px;
  font-size: 12.5px;
  color: #8b93a7;
  border-radius: 8px 8px 0 0;
  cursor: pointer;
  user-select: none;
  white-space: nowrap;
}
.tab:hover {
  color: #d6deeb;
  background: #141822;
}
.tab.on {
  color: #e6e8ee;
  background: #0a0c10;
  box-shadow: inset 0 2px 0 #6366f1;
}
.tab .close {
  opacity: 0.5;
  border-radius: 4px;
}
.tab .close:hover {
  opacity: 1;
  background: #262c3a;
}
.led {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: #34d399;
  box-shadow: 0 0 6px #34d399;
  flex-shrink: 0;
}
.led.off {
  background: #64748b;
  box-shadow: none;
}
.tab-add {
  border: none;
  background: transparent;
  color: #8b93a7;
  padding: 6px 8px;
  margin-bottom: 3px;
  border-radius: 6px;
  cursor: pointer;
  display: grid;
  place-items: center;
}
.tab-add:hover {
  background: #1a1f2b;
  color: #fff;
}
.tools {
  display: flex;
  gap: 2px;
  padding-bottom: 4px;
}
.tb {
  color: #a3aabd !important;
}
.screens {
  flex: 1;
  min-height: 0;
  position: relative;
}
.screen {
  position: absolute;
  inset: 0;
  padding: 10px 6px 6px 14px;
}
.screen :deep(.xterm-viewport) {
  background: transparent !important;
}
.foot {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 8px 12px;
  border-top: 1px solid #1c212c;
  background: #0e1117;
}
.cmd {
  max-width: 420px;
}
.hint {
  margin-left: auto;
  color: #5b6377;
}
@media (max-width: 720px) {
  .hint {
    display: none;
  }
}
</style>
