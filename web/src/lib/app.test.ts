import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest'

beforeEach(() => {
  vi.useFakeTimers()
})

afterEach(() => {
  vi.useRealTimers()
})

// Import after fake timers are enabled so setTimeout is controlled.
const { app } = await import('./app.svelte')

describe('AppState', () => {
  it('starts not ready', () => {
    // Fresh state: ready defaults to false
    expect(app.ready).toBe(false)
  })

  it('defaults to authenticated true', () => {
    expect(app.authenticated).toBe(true)
  })

  it('defaults to local true', () => {
    expect(app.local).toBe(true)
  })

  it('defaults to needsPin false', () => {
    expect(app.needsPin).toBe(false)
  })

  it('has empty settings with expected default keys', () => {
    expect(app.settings).toEqual({ ollamaUrl: '', embeddingModel: '', chatModel: '' })
  })

  it('starts with empty toasts array', () => {
    expect(app.toasts).toEqual([])
  })

  it('toast() adds a toast with info kind by default', () => {
    app.toast('hello')
    expect(app.toasts.length).toBe(1)
    expect(app.toasts[0].message).toBe('hello')
    expect(app.toasts[0].kind).toBe('info')
    expect(app.toasts[0].id).toBeDefined()
  })

  it('toast() accepts a custom kind', () => {
    app.toast('success!', 'success')
    const last = app.toasts[app.toasts.length - 1]
    expect(last.kind).toBe('success')
  })

  it('toast() generates unique ids', () => {
    app.toast('first')
    app.toast('second')
    expect(app.toasts.length).toBeGreaterThanOrEqual(2)
    const ids = app.toasts.map((t) => t.id)
    expect(new Set(ids).size).toBe(ids.length)
  })

  it('dismiss() removes a toast by id', () => {
    app.toast('removable')
    const id = app.toasts[app.toasts.length - 1].id
    app.dismiss(id)
    expect(app.toasts.find((t) => t.id === id)).toBeUndefined()
  })

  it('dismiss() on non-existent id does nothing', () => {
    const before = app.toasts.length
    app.dismiss('nonexistent')
    expect(app.toasts.length).toBe(before)
  })

  it('toast auto-dismisses after timeout', () => {
    app.toasts = [] // reset
    app.toast('temp')
    expect(app.toasts.length).toBe(1)
    vi.advanceTimersByTime(4200)
    expect(app.toasts.length).toBe(0)
  })

  it('multiple toasts each auto-dismiss independently', () => {
    app.toasts = [] // reset
    app.toast('a')
    vi.advanceTimersByTime(2000)
    app.toast('b')
    expect(app.toasts.length).toBe(2)
    vi.advanceTimersByTime(2200) // 'a' should be dismissed (4200ms total)
    expect(app.toasts.length).toBe(1)
    expect(app.toasts[0].message).toBe('b')
    vi.advanceTimersByTime(2000) // 'b' dismissed
    expect(app.toasts.length).toBe(0)
  })
})
