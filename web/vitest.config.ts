import { defineConfig } from 'vitest/config'
import { svelte } from '@sveltejs/vite-plugin-svelte'

// Vitest config for Context Forge frontend unit tests.
// Tests run in jsdom so router/history APIs are available. The svelte plugin
// is configured for client-side compilation so @testing-library/svelte can
// mount components.
export default defineConfig({
  plugins: [svelte({ hot: false, compilerOptions: { runes: true } })],
  test: {
    environment: 'jsdom',
    globals: true,
    include: ['src/**/*.test.ts'],
    setupFiles: ['src/test/setup.ts'],
    coverage: {
      provider: 'v8',
      reporter: 'text',
      include: ['src/lib/**', 'src/components/**']
    }
  },
  resolve: {
    conditions: ['browser']
  }
})
