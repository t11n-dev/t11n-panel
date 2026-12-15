<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { EditorView, basicSetup } from 'codemirror'
import { EditorState, Compartment } from '@codemirror/state'
import { keymap } from '@codemirror/view'
import { indentWithTab } from '@codemirror/commands'
import { oneDark } from '@codemirror/theme-one-dark'
import { StreamLanguage } from '@codemirror/language'
import type { Extension } from '@codemirror/state'

const props = withDefaults(defineProps<{ modelValue: string; filename?: string; language?: string; height?: string; readonly?: boolean }>(), {
  height: '100%',
})
const emit = defineEmits<{ 'update:modelValue': [string]; save: [] }>()

const el = ref<HTMLElement>()
let view: EditorView | null = null
const lang = new Compartment()

async function languageFor(name: string): Promise<Extension> {
  const ext = (props.language ?? name.split('.').pop() ?? '').toLowerCase()
  const base = name.split('/').pop()?.toLowerCase() ?? ''
  switch (ext) {
    case 'js': case 'mjs': case 'cjs': case 'jsx':
      return (await import('@codemirror/lang-javascript')).javascript({ jsx: true })
    case 'ts': case 'tsx':
      return (await import('@codemirror/lang-javascript')).javascript({ typescript: true, jsx: ext === 'tsx' })
    case 'json':
      return (await import('@codemirror/lang-json')).json()
    case 'py':
      return (await import('@codemirror/lang-python')).python()
    case 'php':
      return (await import('@codemirror/lang-php')).php()
    case 'html': case 'htm': case 'vue':
      return (await import('@codemirror/lang-html')).html()
    case 'css': case 'scss':
      return (await import('@codemirror/lang-css')).css()
    case 'yml': case 'yaml':
      return (await import('@codemirror/lang-yaml')).yaml()
    case 'md':
      return (await import('@codemirror/lang-markdown')).markdown()
    case 'sql':
      return (await import('@codemirror/lang-sql')).sql()
    case 'sh': case 'bash': case 'zsh': case 'env':
      return StreamLanguage.define((await import('@codemirror/legacy-modes/mode/shell')).shell)
    case 'conf': case 'nginx':
      return StreamLanguage.define((await import('@codemirror/legacy-modes/mode/nginx')).nginx)
    case 'toml':
      return StreamLanguage.define((await import('@codemirror/legacy-modes/mode/toml')).toml)
    case 'go':
      return StreamLanguage.define((await import('@codemirror/legacy-modes/mode/go')).go)
    case 'rs':
      return StreamLanguage.define((await import('@codemirror/legacy-modes/mode/rust')).rust)
    case 'dockerfile':
      return StreamLanguage.define((await import('@codemirror/legacy-modes/mode/dockerfile')).dockerFile)
  }
  if (base === 'dockerfile') return StreamLanguage.define((await import('@codemirror/legacy-modes/mode/dockerfile')).dockerFile)
  if (base.startsWith('.env') || base.endsWith('rc') || base === 'crontab') {
    return StreamLanguage.define((await import('@codemirror/legacy-modes/mode/shell')).shell)
  }
  return []
}

onMounted(async () => {
  view = new EditorView({
    parent: el.value!,
    state: EditorState.create({
      doc: props.modelValue,
      extensions: [
        basicSetup,
        oneDark,
        keymap.of([
          indentWithTab,
          { key: 'Mod-s', preventDefault: true, run: () => (emit('save'), true) },
        ]),
        lang.of([]),
        EditorState.readOnly.of(!!props.readonly),
        EditorView.updateListener.of((u) => u.docChanged && emit('update:modelValue', u.state.doc.toString())),
        EditorView.theme({
          '&': { height: '100%', fontSize: '13px', backgroundColor: 'var(--code-bg)' },
          '.cm-scroller': { fontFamily: 'var(--mono)', lineHeight: '1.6' },
          '.cm-gutters': { backgroundColor: 'var(--code-bg)', border: 'none' },
        }),
      ],
    }),
  })
  view.dispatch({ effects: lang.reconfigure(await languageFor(props.filename ?? '')) })
})

watch(
  () => props.modelValue,
  (v) => {
    if (view && v !== view.state.doc.toString()) view.dispatch({ changes: { from: 0, to: view.state.doc.length, insert: v } })
  },
)
onBeforeUnmount(() => view?.destroy())
</script>

<template>
  <div ref="el" class="editor" :style="{ height }" />
</template>

<style scoped>
.editor {
  border-radius: 12px;
  overflow: hidden;
  border: 1px solid var(--border);
}
</style>
