// Shared reactive app state (session, settings, toasts) using Svelte 5 runes.

class AppState {
  ready = $state(false)
  authenticated = $state(true)
  local = $state(true)
  host = $state('')
  needsPin = $state(false)
  settings = $state({ ollamaUrl: '', embeddingModel: '', chatModel: '' })
  toasts = $state([])

  toast(message, kind = 'info') {
    const id = Math.random().toString(36).slice(2)
    this.toasts.push({ id, message, kind })
    setTimeout(() => this.dismiss(id), 4200)
  }

  dismiss(id) {
    this.toasts = this.toasts.filter((t) => t.id !== id)
  }
}

export const app = new AppState()
