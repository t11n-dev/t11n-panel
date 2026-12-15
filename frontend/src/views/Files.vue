<script setup lang="ts">
import { computed, h, nextTick, onMounted, onUnmounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import {
  NButton, NButtonGroup, NCard, NDataTable, NInput, NDropdown, NModal, NCheckbox, NProgress, NTooltip, NSpin, NTag, NRadioGroup, NRadioButton,
} from 'naive-ui'
import type { DataTableColumns, DropdownOption } from 'naive-ui'
import {
  FolderOpen, Folder, File, FileText, FileCode2, FileArchive, FileImage, Link2, ArrowUp, RefreshCw, Home, Upload, FolderPlus,
  FilePlus, Trash2, Copy, Scissors, ClipboardPaste, Download, Archive, PackageOpen, Lock, Pencil, Search, ChevronRight, Server,
  SquareTerminal, Save, X, Eye, EyeOff, HardDrive, Globe, Rocket, Container, ScrollText, Settings2,
} from 'lucide-vue-next'
import CodeEditor from '../components/CodeEditor.vue'
import { get, post, upload, download, formatBytes, formatDate, toMs, ApiError } from '../api'
import { useUi } from '../composables/ui'
import { t } from '../i18n'

interface Entry { name: string; size: number; mode: string; perm: string; mtime: string; dir: boolean; link: boolean; target?: string; owner: string; group: string }

const route = useRoute()
const router = useRouter()
const { run, confirm, message } = useUi()

const path = ref(String(route.query.path || '/srv'))
const entries = ref<Entry[]>([])
const loading = ref(false)
const filter = ref('')
const showHidden = ref(localStorage.getItem('t11n.files.hidden') === '1')
const checked = ref<string[]>([])
const pathInput = ref('')
const editingPath = ref(false)
const history = ref<string[]>([])

const join = (dir: string, name: string) => (dir === '/' ? '/' + name : dir + '/' + name)
const parent = (p: string) => (p === '/' ? '/' : p.replace(/\/[^/]+\/?$/, '') || '/')

async function load(p = path.value, push = true) {
  loading.value = true
  try {
    const r = await get<{ path: string; entries: Entry[] }>(`/files/list?path=${encodeURIComponent(p)}`)
    if (push && r.path !== path.value) history.value.push(path.value)
    path.value = r.path
    entries.value = r.entries ?? []
    checked.value = []
    if (route.query.path !== r.path) router.replace({ query: { path: r.path } })
  } catch (e) {
    message.error((e as ApiError).message)
  } finally {
    loading.value = false
  }
}
onMounted(() => load(path.value, false))
watch(showHidden, (v) => localStorage.setItem('t11n.files.hidden', v ? '1' : '0'))

const crumbs = computed(() => {
  const parts = path.value.split('/').filter(Boolean)
  return [{ name: '/', path: '/' }, ...parts.map((p, i) => ({ name: p, path: '/' + parts.slice(0, i + 1).join('/') }))]
})
const shown = computed(() => {
  const f = filter.value.trim().toLowerCase()
  return entries.value
    .filter((e) => (showHidden.value || !e.name.startsWith('.')) && (!f || e.name.toLowerCase().includes(f)))
    .sort((a, b) => Number(b.dir) - Number(a.dir) || a.name.localeCompare(b.name))
})
const selected = computed(() => entries.value.filter((e) => checked.value.includes(e.name)))

const places = [
  { label: '/', path: '/', icon: HardDrive },
  { label: 'root', path: '/root', icon: Home },
  { label: 'apps', path: '/srv/apps', icon: Rocket },
  { label: 'www', path: '/srv/www', icon: Globe },
  { label: 'compose', path: '/srv/compose', icon: Container },
  { label: 'backups', path: '/var/backups/t11n', icon: Archive },
  { label: 'logs', path: '/var/log', icon: ScrollText },
  { label: 'etc', path: '/etc', icon: Settings2 },
]

// --- icons ------------------------------------------------------------------------------
const codeExt = /\.(js|mjs|cjs|ts|tsx|jsx|vue|py|php|go|rs|rb|java|c|h|cpp|sh|bash|json|ya?ml|toml|ini|conf|env|sql|html?|css|scss|md|xml|lock)$/i
const archExt = /\.(zip|tar|tgz|gz|bz2|xz|tar\.gz|tar\.xz|7z|rar)$/i
const imgExt = /\.(png|jpe?g|gif|webp|svg|ico|bmp|avif)$/i
function iconFor(e: Entry) {
  if (e.link) return { icon: Link2, color: '#06b6d4' }
  if (e.dir) return { icon: Folder, color: '#f59e0b' }
  if (archExt.test(e.name)) return { icon: FileArchive, color: '#a855f7' }
  if (imgExt.test(e.name)) return { icon: FileImage, color: '#ec4899' }
  if (codeExt.test(e.name) || e.name.startsWith('.')) return { icon: FileCode2, color: '#6366f1' }
  if (/\.(txt|log|csv)$/i.test(e.name)) return { icon: FileText, color: '#64748b' }
  return { icon: File, color: '#94a3b8' }
}
const isArchive = (e: Entry) => !e.dir && /\.(zip|tar|tgz|tar\.gz|tar\.xz|tar\.bz2|tbz2|txz)$/i.test(e.name)

function open(e: Entry) {
  if (e.dir || (e.link && e.target && !/\.[a-z0-9]+$/i.test(e.target))) return load(join(path.value, e.name))
  if (isArchive(e)) return extract(e)
  edit(e)
}

// --- table ----------------------------------------------------------------------------------
const cols = computed<DataTableColumns<Entry>>(() => [
  { type: 'selection' },
  {
    title: t('common.name'), key: 'name', sorter: (a, b) => a.name.localeCompare(b.name),
    render: (e) => {
      const ic = iconFor(e)
      return h('div', { class: 'fname', onDblclick: () => open(e) }, [
        h(ic.icon, { size: 18, color: ic.color, style: 'flex-shrink:0', fill: e.dir ? ic.color + '33' : 'none' }),
        h('a', { onClick: () => open(e) }, e.name),
        e.link ? h('span', { class: 'muted small truncate' }, '→ ' + (e.target ?? '')) : null,
      ])
    },
  },
  { title: t('common.size'), key: 'size', width: 110, sorter: (a, b) => a.size - b.size, render: (e) => (e.dir ? h('span', { class: 'muted' }, '—') : formatBytes(e.size)) },
  {
    title: t('files.perm'), key: 'mode', width: 130,
    render: (e) => h(NTooltip, null, { trigger: () => h('a', { class: 'mono small perm', onClick: () => openChmod([e]) }, e.mode), default: () => e.perm }),
  },
  { title: t('files.owner'), key: 'owner', width: 140, ellipsis: true, render: (e) => h('span', { class: 'small' }, `${e.owner}:${e.group}`) },
  { title: t('files.modified'), key: 'mtime', width: 180, sorter: (a, b) => toMs(a.mtime) - toMs(b.mtime), render: (e) => h('span', { class: 'small muted' }, formatDate(e.mtime)) },
])
const rowProps = (e: Entry) => ({
  onContextmenu: (ev: MouseEvent) => {
    ev.preventDefault()
    if (!checked.value.includes(e.name)) checked.value = [e.name]
    ctx.value = { show: true, x: ev.clientX, y: ev.clientY, entry: e }
  },
  style: 'cursor: default',
})

// --- context menu --------------------------------------------------------------------------------
const ctx = ref<{ show: boolean; x: number; y: number; entry: Entry | null }>({ show: false, x: 0, y: 0, entry: null })
const ico = (c: unknown) => () => h(c as never, { size: 15 })
const ctxOptions = computed<DropdownOption[]>(() => {
  const e = ctx.value.entry
  const multi = selected.value.length > 1
  if (!e) return []
  return [
    { key: 'open', label: e.dir ? t('files.open') : t('files.edit'), icon: ico(e.dir ? FolderOpen : Pencil), show: !multi },
    { key: 'extract', label: t('files.extract'), icon: ico(PackageOpen), show: !multi && isArchive(e) },
    { key: 'download', label: t('files.download'), icon: ico(Download), show: !multi },
    { key: 'terminal', label: t('files.openTerminal'), icon: ico(SquareTerminal), show: !multi && e.dir },
    { type: 'divider', key: 'd1' },
    { key: 'copy', label: t('files.copy'), icon: ico(Copy) },
    { key: 'cut', label: t('files.cut'), icon: ico(Scissors) },
    { key: 'rename', label: t('files.rename'), icon: ico(Pencil), show: !multi },
    { key: 'duplicate', label: t('files.duplicate'), icon: ico(Copy), show: !multi },
    { key: 'compress', label: t('files.compress'), icon: ico(Archive) },
    { key: 'chmod', label: t('files.permissions'), icon: ico(Lock) },
    { key: 'size', label: t('files.calcSize'), icon: ico(HardDrive), show: !multi && e.dir },
    { type: 'divider', key: 'd2' },
    { key: 'delete', label: t('common.delete'), icon: ico(Trash2), props: { style: 'color:#ef4444' } },
  ]
})
function onCtx(key: string) {
  ctx.value.show = false
  const e = ctx.value.entry!
  const sel = selected.value.length ? selected.value : [e]
  const actions: Record<string, () => unknown> = {
    open: () => open(e),
    extract: () => extract(e),
    download: () => download(`/files/download?path=${encodeURIComponent(join(path.value, e.name))}`),
    terminal: () => router.push({ path: '/terminal', query: { cwd: join(path.value, e.name) } }),
    copy: () => setClip('copy', sel),
    cut: () => setClip('cut', sel),
    rename: () => openRename(e),
    duplicate: () => duplicate(e),
    compress: () => openCompress(sel),
    chmod: () => openChmod(sel),
    size: () => calcSize(e),
    delete: () => remove(sel),
  }
  actions[key]?.()
}

// --- operations -----------------------------------------------------------------------------------
const fsop = (op: string, body: Record<string, unknown>) => post(`/files/${op}`, body)

async function newItem(kind: 'mkdir' | 'touch') {
  prompt.value = { open: true, title: kind === 'mkdir' ? t('files.newFolder') : t('files.newFile'), value: '', action: async (name) => {
    if (await run(() => fsop(kind, { path: join(path.value, name) }))) {
      await load()
      if (kind === 'touch') edit({ name } as Entry)
    }
  } }
}
function openRename(e: Entry) {
  prompt.value = { open: true, title: t('files.rename'), value: e.name, action: async (name) => {
    if (name !== e.name && (await run(() => fsop('rename', { path: join(path.value, e.name), to: join(path.value, name) }), t('files.renamed')))) load()
  } }
}
async function duplicate(e: Entry) {
  const dot = e.dir ? -1 : e.name.lastIndexOf('.')
  const name = dot > 0 ? `${e.name.slice(0, dot)} copy${e.name.slice(dot)}` : `${e.name} copy`
  if (await run(() => fsop('copy', { path: join(path.value, e.name), to: join(path.value, name) }))) load()
}
async function remove(sel: Entry[]) {
  const names = sel.map((e) => e.name)
  const ok = await confirm({ title: t('files.deleteTitle', { n: names.length }), content: names.slice(0, 8).join(', ') + (names.length > 8 ? ' …' : ''), danger: true })
  if (!ok) return
  if (await run(() => fsop('delete', { path: path.value, paths: names.map((n) => join(path.value, n)) }), t('common.deleted'))) load()
}
async function calcSize(e: Entry) {
  const p = join(path.value, e.name)
  message.info(t('files.calculating'))
  const r = await run(() => get<{ bytes: number }>(`/files/size?path=${encodeURIComponent(p)}`))
  if (r) message.success(`${e.name}: ${formatBytes(r.bytes)}`)
}

// clipboard
const clip = ref<{ mode: 'copy' | 'cut'; from: string; names: string[] } | null>(null)
function setClip(mode: 'copy' | 'cut', sel: Entry[]) {
  clip.value = { mode, from: path.value, names: sel.map((e) => e.name) }
  message.info(t(mode === 'copy' ? 'files.copied' : 'files.cutDone', { n: sel.length }))
}
async function paste() {
  const c = clip.value
  if (!c) return
  for (const n of c.names) {
    let target = n
    if (c.mode === 'copy' && c.from === path.value) target = `${n} copy`
    const body = { path: join(c.from, n), to: join(path.value, target) }
    if (!(await run(() => fsop(c.mode === 'copy' ? 'copy' : 'rename', body)))) break
  }
  if (c.mode === 'cut') clip.value = null
  load()
}

// archives
const compress = ref({ open: false, name: '', format: 'zip', paths: [] as string[] })
function openCompress(sel: Entry[]) {
  const base = sel.length === 1 ? sel[0]!.name.replace(/\/$/, '') : 'archive'
  compress.value = { open: true, name: base, format: 'zip', paths: sel.map((e) => join(path.value, e.name)) }
}
async function doCompress() {
  const c = compress.value
  c.open = false
  const ext = c.format === 'zip' ? '.zip' : '.tar.gz'
  message.info(t('files.compressing'))
  if (await run(() => fsop('compress', { path: path.value, paths: c.paths, to: join(path.value, c.name + ext) }), t('files.compressed'))) load()
}
async function extract(e: Entry) {
  const base = e.name.replace(/\.(zip|tar\.gz|tgz|tar\.xz|txz|tar\.bz2|tbz2|tar)$/i, '')
  prompt.value = { open: true, title: t('files.extractTo'), value: join(path.value, base), action: async (to) => {
    message.info(t('files.extracting'))
    if (await run(() => fsop('extract', { path: join(path.value, e.name), to }), t('files.extracted'))) load()
  } }
}

// permissions
const chmod = ref({ open: false, paths: [] as string[], bits: [false, false, false, false, false, false, false, false, false], recursive: false, owner: '', origOwner: '' })
const modeStr = computed(() => {
  const b = chmod.value.bits
  return [0, 3, 6].map((i) => (b[i] ? 4 : 0) + (b[i + 1] ? 2 : 0) + (b[i + 2] ? 1 : 0)).join('')
})
function setMode(m: string) {
  const d = m.replace(/^0/, '').padStart(3, '0').slice(-3)
  chmod.value.bits = [...d].flatMap((c) => {
    const n = parseInt(c, 8) || 0
    return [!!(n & 4), !!(n & 2), !!(n & 1)]
  })
}
function openChmod(sel: Entry[]) {
  const e = sel[0]!
  chmod.value = { open: true, paths: sel.map((x) => join(path.value, x.name)), bits: [], recursive: false, owner: `${e.owner}:${e.group}`, origOwner: `${e.owner}:${e.group}` }
  setMode(e.mode)
}
async function doChmod() {
  const c = chmod.value
  for (const p of c.paths) {
    if (!(await run(() => fsop('chmod', { path: p, mode: modeStr.value, recursive: c.recursive })))) return
    if (c.owner !== c.origOwner && !(await run(() => fsop('chown', { path: p, owner: c.owner, recursive: c.recursive })))) return
  }
  c.open = false
  message.success(t('common.saved'))
  load()
}

// prompt modal
const prompt = ref<{ open: boolean; title: string; value: string; action: (v: string) => void | Promise<void> }>({ open: false, title: '', value: '', action: () => {} })
const promptInput = ref<InstanceType<typeof NInput>>()
watch(() => prompt.value.open, (o) => o && nextTick(() => promptInput.value?.focus()))
function submitPrompt() {
  const v = prompt.value.value.trim()
  if (!v) return
  prompt.value.open = false
  prompt.value.action(v)
}

// --- editor -----------------------------------------------------------------------------------------
const editor = ref({ open: false, path: '', content: '', orig: '', loading: false, saving: false, binary: false })
const dirty = computed(() => editor.value.content !== editor.value.orig)
async function edit(e: Pick<Entry, 'name'>) {
  const p = join(path.value, e.name)
  editor.value = { open: true, path: p, content: '', orig: '', loading: true, saving: false, binary: false }
  try {
    const r = await get<{ content: string; binary: boolean; size: number }>(`/files/read?path=${encodeURIComponent(p)}`)
    editor.value = { ...editor.value, content: r.content, orig: r.content, loading: false, binary: r.binary }
  } catch (err) {
    editor.value.open = false
    message.error((err as ApiError).message)
  }
}
async function saveFile() {
  const ed = editor.value
  if (ed.binary || !dirty.value) return
  ed.saving = true
  const ok = await run(() => fsop('write', { path: ed.path, content: ed.content }), t('files.saved'))
  ed.saving = false
  if (ok) {
    ed.orig = ed.content
    load(path.value, false)
  }
}
async function closeEditor() {
  if (dirty.value && !(await confirm({ title: t('files.unsavedTitle'), content: t('files.unsaved'), ok: t('files.discard') }))) return
  editor.value.open = false
}

// --- upload (button + drag & drop) -----------------------------------------------------------------
const fileInput = ref<HTMLInputElement>()
const dragging = ref(false)
const progress = ref<{ pct: number; names: string } | null>(null)
let dragDepth = 0
async function doUpload(files: File[]) {
  if (!files.length) return
  const exists = files.filter((f) => entries.value.some((e) => e.name === f.name))
  let overwrite = false
  if (exists.length) {
    overwrite = await confirm({ title: t('files.overwriteTitle'), content: exists.map((f) => f.name).join(', '), ok: t('files.overwrite') })
    if (!overwrite) return
  }
  progress.value = { pct: 0, names: files.length === 1 ? files[0]!.name : t('files.nFiles', { n: files.length }) }
  try {
    await upload(path.value, files, overwrite, (p) => progress.value && (progress.value.pct = p))
    message.success(t('files.uploaded', { n: files.length }))
  } catch (e) {
    message.error((e as ApiError).message)
  } finally {
    progress.value = null
    load(path.value, false)
  }
}
function onPick(ev: Event) {
  const input = ev.target as HTMLInputElement
  doUpload(Array.from(input.files ?? []))
  input.value = ''
}
function onDragEnter(e: DragEvent) {
  if (!e.dataTransfer?.types.includes('Files')) return
  dragDepth++
  dragging.value = true
}
function onDragLeave() {
  if (--dragDepth <= 0) {
    dragDepth = 0
    dragging.value = false
  }
}
function onDrop(e: DragEvent) {
  dragDepth = 0
  dragging.value = false
  const files = Array.from(e.dataTransfer?.files ?? []).filter((f) => f.size > 0 || f.type)
  doUpload(files)
}

// --- keyboard shortcuts --------------------------------------------------------------------------------
function onKey(e: KeyboardEvent) {
  if (editor.value.open || prompt.value.open || (e.target as HTMLElement)?.closest('input,textarea,.cm-editor')) return
  const mod = e.metaKey || e.ctrlKey
  if (e.key === 'Delete' && selected.value.length) remove(selected.value)
  else if (e.key === 'Backspace' && !mod) load(parent(path.value))
  else if (mod && e.key === 'c' && selected.value.length) setClip('copy', selected.value)
  else if (mod && e.key === 'x' && selected.value.length) setClip('cut', selected.value)
  else if (mod && e.key === 'v' && clip.value) paste()
  else if (mod && e.key === 'a') {
    e.preventDefault()
    checked.value = shown.value.map((x) => x.name)
  } else if (e.key === 'F2' && selected.value.length === 1) openRename(selected.value[0]!)
  else return
}
onMounted(() => window.addEventListener('keydown', onKey))
onUnmounted(() => window.removeEventListener('keydown', onKey))

function goPath() {
  editingPath.value = false
  if (pathInput.value.trim()) load(pathInput.value.trim())
}
function back() {
  const p = history.value.pop()
  if (p) load(p, false)
}
</script>

<template>
  <div class="fm" @dragenter.prevent="onDragEnter" @dragover.prevent @dragleave.prevent="onDragLeave" @drop.prevent="onDrop">
    <aside class="places">
      <div class="label" style="padding: 0 10px 8px">{{ t('files.places') }}</div>
      <a v-for="p in places" :key="p.path" class="place" :class="{ on: path === p.path }" @click="load(p.path)">
        <component :is="p.icon" :size="16" />{{ p.label }}
      </a>
      <div class="place-hint muted small">
        <p>{{ t('files.shortcuts') }}</p>
        <p><kbd>Del</kbd> {{ t('common.delete') }} · <kbd>F2</kbd> {{ t('files.rename') }}</p>
        <p><kbd>⌘C</kbd> <kbd>⌘X</kbd> <kbd>⌘V</kbd> · <kbd>⌫</kbd> {{ t('files.up') }}</p>
      </div>
    </aside>

    <section class="main">
      <div class="toolbar">
        <n-button-group size="small">
          <n-button :disabled="!history.length" @click="back"><ChevronRight :size="15" style="transform: rotate(180deg)" /></n-button>
          <n-button :disabled="path === '/'" @click="load(parent(path))"><ArrowUp :size="15" /></n-button>
          <n-button @click="load(path, false)"><RefreshCw :size="14" /></n-button>
        </n-button-group>

        <div class="crumbs" @dblclick="pathInput = path; editingPath = true">
          <n-input v-if="editingPath" v-model:value="pathInput" size="small" class="mono" autofocus @blur="goPath" @keyup.enter="goPath" @keyup.esc="editingPath = false" />
          <template v-else>
            <Server :size="14" class="muted" />
            <template v-for="(c, i) in crumbs" :key="c.path">
              <ChevronRight v-if="i > 1" :size="13" class="muted" />
              <a class="crumb" @click="load(c.path)">{{ c.name }}</a>
            </template>
            <a class="crumb edit" :title="t('files.editPath')" @click="pathInput = path; editingPath = true"><Pencil :size="12" /></a>
          </template>
        </div>

        <n-input v-model:value="filter" size="small" :placeholder="t('common.search')" clearable style="width: 180px">
          <template #prefix><Search :size="14" /></template>
        </n-input>
        <n-tooltip>
          <template #trigger>
            <n-button size="small" quaternary @click="showHidden = !showHidden"><component :is="showHidden ? Eye : EyeOff" :size="15" /></n-button>
          </template>
          {{ t('files.hidden') }}
        </n-tooltip>
      </div>

      <div class="actions">
        <n-button size="small" type="primary" @click="fileInput?.click()"><Upload :size="14" style="margin-right: 6px" />{{ t('files.upload') }}</n-button>
        <input ref="fileInput" type="file" multiple hidden @change="onPick" />
        <n-button size="small" @click="newItem('mkdir')"><FolderPlus :size="14" style="margin-right: 6px" />{{ t('files.newFolder') }}</n-button>
        <n-button size="small" @click="newItem('touch')"><FilePlus :size="14" style="margin-right: 6px" />{{ t('files.newFile') }}</n-button>
        <n-button size="small" quaternary @click="router.push({ path: '/terminal', query: { cwd: path } })"><SquareTerminal :size="14" style="margin-right: 6px" />{{ t('nav.terminal') }}</n-button>
        <div class="grow" />
        <template v-if="selected.length">
          <n-tag size="small" round :bordered="false" type="info">{{ t('files.selected', { n: selected.length }) }}</n-tag>
          <n-button size="small" quaternary @click="setClip('copy', selected)"><Copy :size="14" /></n-button>
          <n-button size="small" quaternary @click="setClip('cut', selected)"><Scissors :size="14" /></n-button>
          <n-button size="small" quaternary @click="openCompress(selected)"><Archive :size="14" /></n-button>
          <n-button size="small" quaternary @click="openChmod(selected)"><Lock :size="14" /></n-button>
          <n-button v-if="selected.length === 1" size="small" quaternary @click="download(`/files/download?path=${encodeURIComponent(join(path, selected[0]!.name))}`)"><Download :size="14" /></n-button>
          <n-button size="small" quaternary type="error" @click="remove(selected)"><Trash2 :size="14" /></n-button>
        </template>
        <n-button v-if="clip" size="small" secondary type="primary" @click="paste">
          <ClipboardPaste :size="14" style="margin-right: 6px" />{{ t('files.pasteN', { n: clip.names.length }) }}
        </n-button>
        <n-button v-if="clip" size="small" quaternary @click="clip = null"><X :size="14" /></n-button>
      </div>

      <n-card class="list" content-style="padding: 0">
        <n-data-table
          v-model:checked-row-keys="checked"
          :columns="cols"
          :data="shown"
          :loading="loading"
          :row-key="(e: Entry) => e.name"
          :row-props="rowProps"
          :bordered="false"
          size="small"
          :max-height="'calc(100vh - 260px)'"
          virtual-scroll
        />
        <div class="status muted small">
          {{ t('files.summary', { d: shown.filter((e) => e.dir).length, f: shown.filter((e) => !e.dir).length }) }}
          · {{ formatBytes(shown.reduce((s, e) => s + (e.dir ? 0 : e.size), 0)) }}
          <span class="grow" />
          {{ t('files.dropHint') }}
        </div>
      </n-card>

      <div v-if="dragging" class="drop"><div><Upload :size="34" /><p>{{ t('files.dropHere', { path }) }}</p></div></div>
      <div v-if="progress" class="upbar">
        <n-spin :size="14" /><span class="truncate grow">{{ progress.names }}</span>
        <n-progress type="line" :percentage="progress.pct" style="width: 160px" :height="6" />
      </div>
    </section>

    <n-dropdown :show="ctx.show" :x="ctx.x" :y="ctx.y" :options="ctxOptions" trigger="manual" placement="bottom-start" @select="onCtx" @clickoutside="ctx.show = false" />

    <n-modal v-model:show="prompt.open" preset="card" :title="prompt.title" style="max-width: 480px" :bordered="false">
      <n-input ref="promptInput" v-model:value="prompt.value" class="mono" @keyup.enter="submitPrompt" />
      <template #footer><n-button type="primary" block @click="submitPrompt">{{ t('common.ok') }}</n-button></template>
    </n-modal>

    <n-modal v-model:show="compress.open" preset="card" :title="t('files.compress')" style="max-width: 480px" :bordered="false">
      <div class="stack">
        <n-input v-model:value="compress.name" class="mono" />
        <n-radio-group v-model:value="compress.format">
          <n-radio-button value="zip">.zip</n-radio-button>
          <n-radio-button value="tgz">.tar.gz</n-radio-button>
        </n-radio-group>
        <div class="muted small">{{ t('files.nItems', { n: compress.paths.length }) }}</div>
      </div>
      <template #footer><n-button type="primary" block @click="doCompress">{{ t('files.compress') }}</n-button></template>
    </n-modal>

    <n-modal v-model:show="chmod.open" preset="card" :title="t('files.permissions')" style="max-width: 460px" :bordered="false">
      <table class="perm-grid">
        <thead><tr><th></th><th>{{ t('files.read') }}</th><th>{{ t('files.write') }}</th><th>{{ t('files.exec') }}</th></tr></thead>
        <tbody>
          <tr v-for="(who, wi) in ['owner', 'group', 'others']" :key="who">
            <td>{{ t('files.' + who) }}</td>
            <td v-for="b in 3" :key="b"><n-checkbox v-model:checked="chmod.bits[wi * 3 + b - 1]" /></td>
          </tr>
        </tbody>
      </table>
      <div class="row" style="margin: 14px 0">
        <n-input :value="modeStr" class="mono" style="width: 90px" @update:value="setMode" />
        <n-input v-model:value="chmod.owner" class="mono" :placeholder="'user:group'" />
      </div>
      <n-checkbox v-model:checked="chmod.recursive">{{ t('files.recursive') }}</n-checkbox>
      <template #footer><n-button type="primary" block @click="doChmod">{{ t('common.apply') }}</n-button></template>
    </n-modal>

    <n-modal :show="editor.open" :mask-closable="false" :close-on-esc="false" @update:show="closeEditor">
      <div class="editor-shell">
        <div class="editor-head">
          <FileCode2 :size="16" />
          <span class="mono truncate grow">{{ editor.path }}</span>
          <span v-if="dirty" class="dot" :title="t('files.unsaved')" />
          <span class="muted small">⌘S</span>
          <n-button size="small" type="primary" :disabled="!dirty || editor.binary" :loading="editor.saving" @click="saveFile"><Save :size="14" style="margin-right: 6px" />{{ t('common.save') }}</n-button>
          <n-button size="small" quaternary @click="closeEditor"><X :size="16" /></n-button>
        </div>
        <div v-if="editor.loading" class="row" style="justify-content: center; flex: 1"><n-spin /></div>
        <div v-else-if="editor.binary" class="row muted" style="justify-content: center; flex: 1">{{ t('files.binary') }}</div>
        <CodeEditor v-else v-model="editor.content" :filename="editor.path" height="100%" class="editor-body" @save="saveFile" />
      </div>
    </n-modal>
  </div>
</template>

<style scoped>
.fm {
  display: grid;
  grid-template-columns: 200px minmax(0, 1fr);
  gap: 18px;
  padding: 20px 24px 28px;
  position: relative;
  max-width: 1600px;
  margin: 0 auto;
}
.places {
  display: flex;
  flex-direction: column;
  gap: 2px;
  padding-top: 6px;
}
.place {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 8px 10px;
  border-radius: 8px;
  cursor: pointer;
  font-size: 13.5px;
  color: var(--text);
}
.place:hover {
  background: var(--surface-2);
}
.place.on {
  background: color-mix(in srgb, var(--brand-a) 14%, transparent);
  color: var(--brand-a);
  font-weight: 600;
}
.place-hint {
  margin-top: 24px;
  padding: 0 10px;
  line-height: 1.5;
}
.place-hint p {
  margin: 0 0 6px;
}
kbd {
  font-family: var(--mono);
  font-size: 10.5px;
  padding: 1px 5px;
  border-radius: 4px;
  border: 1px solid var(--border);
  background: var(--surface);
}
.main {
  min-width: 0;
  position: relative;
}
.toolbar,
.actions {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 10px;
  flex-wrap: wrap;
}
.crumbs {
  flex: 1;
  min-width: 200px;
  display: flex;
  align-items: center;
  gap: 4px;
  height: 30px;
  padding: 0 10px;
  border: 1px solid var(--border);
  border-radius: 8px;
  background: var(--surface);
  overflow: hidden;
  font-size: 13px;
}
.crumbs .n-input {
  margin: 0 -10px;
}
.crumb {
  cursor: pointer;
  padding: 2px 5px;
  border-radius: 5px;
  white-space: nowrap;
}
.crumb:hover {
  background: var(--surface-2);
}
.crumb.edit {
  margin-left: auto;
  color: var(--muted);
  display: inline-flex;
}
.list :deep(.fname) {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
}
.list :deep(.fname a) {
  cursor: pointer;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.list :deep(.fname a:hover) {
  color: var(--brand-a);
}
.list :deep(.perm) {
  cursor: pointer;
}
.status {
  display: flex;
  gap: 6px;
  padding: 10px 16px;
  border-top: 1px solid var(--border);
}
.drop {
  position: absolute;
  inset: 0;
  z-index: 5;
  display: grid;
  place-items: center;
  border: 2px dashed var(--brand-a);
  border-radius: 14px;
  background: color-mix(in srgb, var(--brand-a) 10%, color-mix(in srgb, var(--bg) 85%, transparent));
  backdrop-filter: blur(2px);
  color: var(--brand-a);
  text-align: center;
  font-weight: 600;
  pointer-events: none;
}
.upbar {
  position: fixed;
  right: 24px;
  bottom: 24px;
  z-index: 20;
  display: flex;
  align-items: center;
  gap: 12px;
  width: 380px;
  padding: 12px 16px;
  border-radius: 12px;
  background: var(--surface);
  border: 1px solid var(--border);
  box-shadow: 0 16px 40px -16px rgba(0, 0, 0, 0.5);
}
.perm-grid {
  width: 100%;
  border-collapse: collapse;
  text-align: center;
}
.perm-grid th {
  font-weight: 600;
  font-size: 12.5px;
  color: var(--muted);
  padding-bottom: 8px;
}
.perm-grid td {
  padding: 6px 0;
}
.perm-grid td:first-child {
  text-align: left;
  font-weight: 550;
}
.editor-shell {
  width: min(1400px, calc(100vw - 32px));
  height: calc(100vh - 48px);
  display: flex;
  flex-direction: column;
  background: var(--code-bg);
  border-radius: 14px;
  overflow: hidden;
  border: 1px solid var(--border);
  color: #c9d1d9;
}
.editor-head {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 10px 14px;
  border-bottom: 1px solid #1f2430;
  font-size: 13px;
}
.editor-body {
  flex: 1;
  border: none;
  border-radius: 0;
}
.dot {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  background: #f59e0b;
}
@media (max-width: 900px) {
  .fm {
    grid-template-columns: 1fr;
    padding: 14px;
  }
  .places {
    flex-direction: row;
    overflow-x: auto;
  }
  .place-hint,
  .places > .label {
    display: none;
  }
}
</style>
