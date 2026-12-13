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

  it('system mode responds to matchMedia change to dark', async () => {
    // Override matchMedia to start with light system, then switch to dark.
    let changeCb = null
    vi.stubGlobal('matchMedia', (query) => ({
      matches: false,
      media: query,
      onchange: null,
      addEventListener: (event, cb) => {
        if (event === 'change') changeCb = cb
      },
      removeEventListener: () => {},
      addListener: () => {},
      removeListener: () => {},
      dispatchEvent: () => false
    }))
    const theme = await importTheme()
    // Initially light.
    expect(theme.resolved).toBe('light')
    expect(document.documentElement.classList.contains('dark')).toBe(false)

    // Simulate system switching to dark.
    changeCb({ matches: true })
    expect(theme.systemDark).toBe(true)
    expect(theme.resolved).toBe('dark')
    expect(document.documentElement.classList.contains('dark')).toBe(true)
    expect(document.documentElement.dataset.theme).toBe('dark')
    vi.unstubAllGlobals()
  })

  it('system mode responds to matchMedia change to light', async () => {
    let changeCb = null
    vi.stubGlobal('matchMedia', (query) => ({
      matches: true,
      media: query,
      onchange: null,
      addEventListener: (event, cb) => {
        if (event === 'change') changeCb = cb
      },
      removeEventListener: () => {},
      addListener: () => {},
      removeListener: () => {},
      dispatchEvent: () => false
    }))
    const theme = await importTheme()
    // Initially dark.
    expect(theme.resolved).toBe('dark')

    // Simulate system switching to light.
    changeCb({ matches: false })
    expect(theme.systemDark).toBe(false)
    expect(theme.resolved).toBe('light')
    expect(document.documentElement.classList.contains('dark')).toBe(false)
    vi.unstubAllGlobals()
  })

  it('non-system mode does not change on matchMedia event', async () => {
    let changeCb = null
    vi.stubGlobal('matchMedia', (query) => ({
      matches: false,
      media: query,
      onchange: null,
      addEventListener: (event, cb) => {
        if (event === 'change') changeCb = cb
      },
      removeEventListener: () => {},
      addListener: () => {},
      removeListener: () => {},
      dispatchEvent: () => false
    }))
    const theme = await importTheme()
    theme.set('dark') // explicit dark, not system
    changeCb({ matches: false })
    // Still dark because mode is not system.
    expect(theme.resolved).toBe('dark')
    vi.unstubAllGlobals()
  })
})
