import { defineConfig } from 'vite'
import type { Plugin } from 'vite'
import vue from '@vitejs/plugin-vue'
import { fileURLToPath } from 'node:url'
import { readdirSync, readFileSync, statSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { brotliCompressSync, gzipSync, constants } from 'node:zlib'

const outDir = fileURLToPath(new URL('../internal/webui/dist', import.meta.url))

// Precompress text assets once at build time: the Go server serves the
// .br/.gz files directly, so a small VPS spends no CPU compressing per request.
function precompress(): Plugin {
  const walk = (dir: string): string[] =>
    readdirSync(dir).flatMap((n) => {
      const p = join(dir, n)
      return statSync(p).isDirectory() ? walk(p) : [p]
    })
  return {
    name: 't11n-precompress',
    apply: 'build',
    closeBundle() {
      for (const f of walk(outDir)) {
        if (!/\.(js|css|html|svg|json|txt|map)$/.test(f)) continue
        const src = readFileSync(f)
        if (src.length < 1024) continue
        const br = brotliCompressSync(src, { params: { [constants.BROTLI_PARAM_QUALITY]: 11 } })
        if (br.length < src.length) writeFileSync(f + '.br', br)
        const gz = gzipSync(src, { level: 9 })
        if (gz.length < src.length) writeFileSync(f + '.gz', gz)
      }
    },
  }
}

export default defineConfig({
  plugins: [vue(), precompress()],
  build: {
    // Embedded into the Go binary by internal/webui.
    outDir,
    emptyOutDir: true,
    target: 'es2022',
    chunkSizeWarningLimit: 1200,
    rollupOptions: {
      output: {
        manualChunks(id) {
          if (id.includes('node_modules')) {
            if (id.includes('naive-ui') || id.includes('vueuc') || id.includes('css-render') || id.includes('date-fns')) return 'ui'
            if (id.includes('@codemirror') || id.includes('@lezer') || id.includes('codemirror')) return 'editor'
            if (id.includes('@xterm')) return 'xterm'
            if (id.includes('lucide')) return 'icons'
            if (id.includes('vue')) return 'vue'
          }
        },
      },
    },
  },
  server: {
    proxy: { '/api': { target: 'http://127.0.0.1:28443', ws: true } },
  },
})
