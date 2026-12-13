import { defineConfig } from 'vite'
import { svelte } from '@sveltejs/vite-plugin-svelte'
import tailwindcss from '@tailwindcss/vite'
import { apiTarget, webPort } from './ctxconfig'

// The build output is embedded into the Go binary. Routes use the History API,
// so the dev server must fall back to index.html for deep links. The host,
// ports and the /api and /v1 proxy target all come from the shared root
// ctxforge.config.json (see ctxconfig.ts), so `serve` and Vite agree on one port.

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
    port: webPort,
    proxy: {
      '/api': apiTarget,
      '/v1': apiTarget
    }
  }
})
