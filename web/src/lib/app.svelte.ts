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
  settings = $state<AppSettings>({ ollamaUrl: '', embeddingModel: '', chatModel: '' })
  toasts = $state<Toast[]>([])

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
