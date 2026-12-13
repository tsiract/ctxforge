import { describe, it, expect, beforeEach } from 'vitest'
import { matchPath } from './router.svelte.js'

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
