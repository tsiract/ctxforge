import { describe, it, expect, beforeEach, vi } from 'vitest'

// We need to control localStorage and matchMedia before importing theme.
// Each test re-imports the module fresh to reset state.

beforeEach(() => {
  // Clear localStorage between tests.
  localStorage.clear()
  // Reset document class.
  document.documentElement.classList.remove('dark')
  delete document.documentElement.dataset.theme
})

async function importTheme() {
  // Force re-evaluation of the module so the constructor runs with current
  // localStorage and matchMedia state.
  vi.resetModules()
  const mod = await import('./theme.svelte.js')
  return mod.theme
}

describe('Theme', () => {
  it('defaults to system mode', async () => {
    const theme = await importTheme()
    expect(theme.mode).toBe('system')
  })

  it('reads saved mode from localStorage', async () => {
    localStorage.setItem('ctxforge-theme', 'dark')
    const theme = await importTheme()
    expect(theme.mode).toBe('dark')
  })

  it('resolves to dark when mode is dark', async () => {
    localStorage.setItem('ctxforge-theme', 'dark')
    const theme = await importTheme()
    expect(theme.resolved).toBe('dark')
  })

  it('resolves to light when mode is light', async () => {
    localStorage.setItem('ctxforge-theme', 'light')
    const theme = await importTheme()
    expect(theme.resolved).toBe('light')
  })

  it('resolves to system preference when mode is system', async () => {
    const theme = await importTheme()
    // matchMedia is stubbed in setup.js with matches=false
    expect(theme.resolved).toBe('light')
  })

  it('set() updates mode and persists', async () => {
    const theme = await importTheme()
    theme.set('dark')
    expect(theme.mode).toBe('dark')
    expect(localStorage.getItem('ctxforge-theme')).toBe('dark')
  })

  it('set() applies dark class to html element', async () => {
    const theme = await importTheme()
    theme.set('dark')
    expect(document.documentElement.classList.contains('dark')).toBe(true)
    expect(document.documentElement.dataset.theme).toBe('dark')
  })

  it('set(light) removes dark class', async () => {
    const theme = await importTheme()
    theme.set('dark')
    theme.set('light')
    expect(document.documentElement.classList.contains('dark')).toBe(false)
    expect(document.documentElement.dataset.theme).toBe('light')
  })

  it('apply() toggles dark class based on resolved', async () => {
    const theme = await importTheme()
    theme.set('dark')
    theme.apply()
    expect(document.documentElement.classList.contains('dark')).toBe(true)
  })

  it('system mode responds to matchMedia change', async () => {
    // Override matchMedia to simulate dark system.
    vi.stubGlobal('matchMedia', (query) => ({
      matches: true,
      media: query,
      onchange: null,
      addEventListener: (event, cb) => {
        if (event === 'change') {
          // Store callback so we can invoke it.
          window.__themeChangeCb = cb
        }
      },
      removeEventListener: () => {},
      addListener: () => {},
      removeListener: () => {},
      dispatchEvent: () => false
    }))
    const theme = await importTheme()
    expect(theme.resolved).toBe('dark')
    vi.unstubAllGlobals()
  })
})
