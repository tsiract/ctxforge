import { defineConfig } from 'vite'
import { svelte } from '@sveltejs/vite-plugin-svelte'
import tailwindcss from '@tailwindcss/vite'

// The build output is embedded into the Go binary. Routes use the History API,
// so the dev server must fall back to index.html for deep links. The /api and
// /v1 proxy targets are set by `ctxforge dev` through CTXFORGE_API_PORT.
const apiPort = process.env.CTXFORGE_API_PORT || '7717'
const apiTarget = `http://127.0.0.1:${apiPort}`

export default defineConfig({
  plugins: [svelte(), tailwindcss()],
  base: '/',
  build: {
    outDir: '../internal/webui/dist',
    emptyOutDir: true,
    target: 'es2022',
    sourcemap: false
  },
  server: {
    port: 5173,
    proxy: {
      '/api': apiTarget,
      '/v1': apiTarget
    }
  }
})
