// History-API router for the local Context Forge UI.
// It keeps real URL paths (no hash), preserves browser history, and wraps
// navigation in the View Transition API when the browser supports it.
import { app } from './app.svelte'
import { clearRequestCache } from './api'

class Router {
  path = $state(window.location.pathname || '/')
  search = $state(window.location.search || '')
  params = $state<Record<string, string>>({})

  constructor() {
    // A history move must always refetch: beginView() cancels the previous
    // view's requests and clearRequestCache() drops the remembered reads, so
    // back/forward re-renders from the server rather than replaying a snapshot.
    // A popstate with no location change is not a move: browsers (notably on
    // mobile) fire one on restore. Tearing the view down then would abort the
    // live page's in-flight reads, and an aborted read never settles — leaving
    // the page stuck loading. So only react when the location actually changed.
    window.addEventListener('popstate', () => {
      if (window.location.pathname + window.location.search === this.full()) return
      app.beginView()
      clearRequestCache()
      this.sync()
    })
  }

  sync(): void {
    this.path = window.location.pathname || '/'
    this.search = window.location.search || ''
  }

  full(): string {
    return this.path + this.search
  }
}

export const router = new Router()

/**
 * Navigate to a new path. Uses pushState (history preserved) unless replace.
 * Runs inside a View Transition for an app-like feel when supported.
 */
export function navigate(to: string, { replace = false }: { replace?: boolean } = {}): void {
  if (to === router.full()) return
  const apply = (): void => {
    // A new view: cancel the previous view's in-flight requests so fast link
    // clicks do not race. Loaded reads stay memoized (only a history move or a
    // write empties that cache) so moving between pages stays instant.
    app.beginView()
    if (replace) window.history.replaceState({}, '', to)
    else window.history.pushState({}, '', to)
    router.sync()
  }
  if (typeof document !== 'undefined' && document.startViewTransition) {
    document.startViewTransition(apply)
  } else {
    apply()
  }
}

/**
 * Match the current path against a pattern like "/knowledge/:id".
 * Returns the extracted params or null when it does not match.
 */
export function matchPath(path: string, pattern: string): Record<string, string> | null {
  const p = path.split('?')[0].replace(/\/+$/, '') || '/'
  const pat = pattern.replace(/\/+$/, '') || '/'
  if (pat === '/') return p === '/' ? {} : null
  const pp = pat.split('/').filter(Boolean)
  const cp = p.split('/').filter(Boolean)
  if (pp.length !== cp.length) return null
  const params: Record<string, string> = {}
  for (let i = 0; i < pp.length; i++) {
    if (pp[i].startsWith(':')) params[pp[i].slice(1)] = decodeURIComponent(cp[i])
    else if (pp[i] !== cp[i]) return null
  }
  return params
}
