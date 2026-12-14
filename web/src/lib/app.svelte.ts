// Shared reactive app state (session, settings, toasts) using Svelte 5 runes.
import type { AppSettings } from './types'

/** One transient notification shown by the Toasts component. */
export interface Toast {
  id: string
  message: string
  kind: string
}

class AppState {
  ready = $state(false)
  authenticated = $state(true)
  local = $state(true)
  host = $state('')
  needsPin = $state(false)
  settings = $state<AppSettings>({ llmUrl: '', embeddingModel: '', chatModel: '' })
  toasts = $state<Toast[]>([])

  // Number of in-flight page requests. The admin header shows a sliding blue bar
  // while this is above zero, so a slow page is observable instead of frozen.
  loading = $state(0)

  // Writes issued for the current view. Beginning a new view aborts the previous
  // view's in-flight writes, so a fast link click cannot leave a write racing a
  // view that is gone. Reads are idempotent and memoized, so they are left to
  // settle (see lib/api.ts) — aborting one would risk a page stuck loading.
  #inflight = new AbortController()

  /** Signal attached to every write, replaced at each view change. */
  get signal(): AbortSignal {
    return this.#inflight.signal
  }

  /**
   * Begin a fresh view: cancel the previous view's in-flight writes so fast
   * link clicks do not race, and reset the loading bar. Loaded data is cached
   * in `lib/api.ts`; a history move also empties that cache there so
   * back/forward always re-requests from the server.
   */
  beginView(): void {
    this.#inflight.abort()
    this.#inflight = new AbortController()
    this.loading = 0
  }

  toast(message: string, kind = 'info'): void {
    const id = Math.random().toString(36).slice(2)
    this.toasts.push({ id, message, kind })
    setTimeout(() => this.dismiss(id), 4200)
  }

  dismiss(id: string): void {
    this.toasts = this.toasts.filter((t) => t.id !== id)
  }
}

export const app = new AppState()
