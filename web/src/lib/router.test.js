import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest'
import { matchPath, navigate, router } from './router.svelte.js'

describe('matchPath', () => {
  it('matches exact root', () => {
    expect(matchPath('/', '/')).toEqual({})
  })

  it('returns null for non-matching root', () => {
    expect(matchPath('/knowledge', '/')).toBeNull()
  })

  it('matches exact path', () => {
    expect(matchPath('/knowledge', '/knowledge')).toEqual({})
  })

  it('returns null for wrong path', () => {
    expect(matchPath('/knowledge', '/settings')).toBeNull()
  })

  it('matches path with param', () => {
    expect(matchPath('/questions/q-auth', '/questions/:id')).toEqual({ id: 'q-auth' })
  })

  it('decodes URI-encoded params', () => {
    expect(matchPath('/questions/hello%20world', '/questions/:id')).toEqual({ id: 'hello world' })
  })

  it('returns null when segment count differs', () => {
    expect(matchPath('/questions/a/b', '/questions/:id')).toBeNull()
  })

  it('matches deeper nested param', () => {
    expect(matchPath('/rewrite/cards/rust/move', '/rewrite/cards/:target/:action')).toEqual({ target: 'rust', action: 'move' })
  })

  it('ignores trailing slash', () => {
    expect(matchPath('/knowledge/', '/knowledge')).toEqual({})
  })

  it('ignores query string in path', () => {
    expect(matchPath('/audit?kind=prompt.submit', '/audit')).toEqual({})
  })

  it('returns null for mismatched literal segment', () => {
    expect(matchPath('/foo/bar', '/foo/baz')).toBeNull()
  })

  it('handles multiple trailing slashes', () => {
    expect(matchPath('/knowledge///', '/knowledge')).toEqual({})
  })
})

describe('router state', () => {
  beforeEach(() => {
    // Reset to a known location before each test.
    window.history.replaceState({}, '', '/')
  })

  it('initializes path from window.location', () => {
    expect(router.path).toBe('/')
  })

  it('initializes search as empty', () => {
    expect(router.search).toBe('')
  })

  it('full() returns path + search', () => {
    window.history.replaceState({}, '', '/knowledge?status=open')
    router.sync()
    expect(router.full()).toBe('/knowledge?status=open')
  })
})

describe('navigate', () => {
  beforeEach(() => {
    window.history.replaceState({}, '', '/')
  })

  it('pushes a new path to history', () => {
    navigate('/knowledge')
    expect(window.location.pathname).toBe('/knowledge')
    expect(router.path).toBe('/knowledge')
  })

  it('updates router.search when navigating with query', () => {
    navigate('/audit?kind=test')
    expect(router.path).toBe('/audit')
    expect(router.search).toBe('?kind=test')
  })

  it('does not push when navigating to the same path', () => {
    // Start at a known path, then try to navigate to the same path.
    window.history.replaceState({}, '', '/knowledge')
    router.sync()
    const beforeLen = window.history.length
    navigate('/knowledge')
    // URL should not change and no new history entry should be added.
    expect(window.location.pathname).toBe('/knowledge')
    expect(window.history.length).toBe(beforeLen)
  })

  it('replace mode uses replaceState', () => {
    const initialLength = window.history.length
    navigate('/settings', { replace: true })
    expect(window.location.pathname).toBe('/settings')
    expect(router.path).toBe('/settings')
    // replaceState does not add a new entry.
    expect(window.history.length).toBe(initialLength)
  })

  it('push mode adds a history entry', () => {
    navigate('/knowledge')
    navigate('/settings')
    expect(window.location.pathname).toBe('/settings')
    // Going back should return to /knowledge.
    window.history.back()
  })
})

describe('router popstate', () => {
  it('syncs on popstate event', () => {
    window.history.pushState({}, '', '/questions')
    router.sync()
    expect(router.path).toBe('/questions')

    // Simulate back navigation.
    window.history.replaceState({}, '', '/knowledge')
    window.dispatchEvent(new PopStateEvent('popstate'))
    // After popstate, router.sync() should have been called.
    expect(router.path).toBe('/knowledge')
  })
})
