// Theme controller. Defaults to the system preference and lets the user pin
// light or dark. The choice is remembered in localStorage and applied by
// toggling `.dark` on <html>, which drives the CSS variables in app.css.

/** The three theme modes the UI offers. */
export type ThemeMode = 'system' | 'light' | 'dark'

const KEY = 'ctxforge-theme'

class Theme {
  mode = $state<ThemeMode>('system')
  systemDark = $state(false)

  constructor() {
    const saved = typeof localStorage !== 'undefined' ? localStorage.getItem(KEY) : null
    if (saved === 'light' || saved === 'dark' || saved === 'system') this.mode = saved

    const mq = typeof window !== 'undefined' ? window.matchMedia('(prefers-color-scheme: dark)') : null
    if (mq) {
      this.systemDark = mq.matches
      mq.addEventListener('change', (e: MediaQueryListEvent) => {
        this.systemDark = e.matches
        if (this.mode === 'system') this.apply()
      })
    }
    this.apply()
  }

  get resolved(): 'light' | 'dark' {
    return this.mode === 'system' ? (this.systemDark ? 'dark' : 'light') : this.mode
  }

  set(mode: ThemeMode): void {
    this.mode = mode
    try {
      localStorage.setItem(KEY, mode)
    } catch {
      /* storage disabled */
    }
    this.apply()
  }

  apply(): void {
    if (typeof document === 'undefined') return
    const dark = this.resolved === 'dark'
    const root = document.documentElement
    root.classList.toggle('dark', dark)
    root.dataset.theme = this.resolved
    root.style.colorScheme = this.resolved
  }
}

export const theme = new Theme()
