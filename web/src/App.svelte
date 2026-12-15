<script lang="ts">
  import { router, matchPath } from './lib/router.svelte'
  import { app } from './lib/app.svelte'
  import { theme } from './lib/theme.svelte'
  import type { ThemeMode } from './lib/theme.svelte'
  import type { Component } from 'svelte'
  import { api } from './lib/api'
  import Link from './components/Link.svelte'
  import Toasts from './components/Toasts.svelte'
  import Lock from './components/Lock.svelte'

  import Dashboard from './routes/Dashboard.svelte'
  import Knowledge from './routes/Knowledge.svelte'
  import Questions from './routes/Questions.svelte'
  import Rewrite from './routes/Rewrite.svelte'
  import Integrations from './routes/Integrations.svelte'
  import Progress from './routes/Progress.svelte'
  import Prompt from './routes/Prompt.svelte'
  import Analyze from './routes/Analyze.svelte'
  import Skills from './routes/Skills.svelte'
  import Audit from './routes/Audit.svelte'
  import Settings from './routes/Settings.svelte'

  const nav = [
    { href: '/', label: 'Dashboard', icon: '◎' },
    { href: '/knowledge', label: 'Knowledge', icon: '❐' },
    { href: '/questions', label: 'Questions', icon: '❓' },
    { href: '/rewrite', label: 'Re-write to', icon: '⇄' },
    { href: '/integrations', label: 'Integrations', icon: '⇄' },
    { href: '/progress', label: 'Progress', icon: '▤' },
    { href: '/prompt', label: 'Prompt', icon: '✎' },
    { href: '/analyze', label: 'Analyze', icon: '⚡' },
    { href: '/skills', label: 'Skills', icon: '✦' },
    { href: '/audit', label: 'Audit', icon: '▦' },
    { href: '/settings', label: 'Settings', icon: '⚙' }
  ]

  // Every route is a static path today (no `:id` segments), so route components
  // take no props and the router's resolved params are used only for matching.
  type RouteComponent = Component<Record<string, never>>

  const routes: { pattern: string; component: RouteComponent }[] = [
    { pattern: '/', component: Dashboard },
    { pattern: '/knowledge', component: Knowledge },
    { pattern: '/questions', component: Questions },
    { pattern: '/rewrite', component: Rewrite },
    { pattern: '/integrations', component: Integrations },
    { pattern: '/progress', component: Progress },
    { pattern: '/prompt', component: Prompt },
    { pattern: '/analyze', component: Analyze },
    { pattern: '/skills', component: Skills },
    { pattern: '/audit', component: Audit },
    { pattern: '/settings', component: Settings }
  ]

  const themeModes: { value: ThemeMode; label: string }[] = [
    { value: 'system', label: 'System' },
    { value: 'light', label: 'Light' },
    { value: 'dark', label: 'Dark' }
  ]

  let menuOpen = $state(false)
  // Resolve the active route component from the current path. Components take no
  // props, so only the component is needed here.
  let Page = $derived.by(() => {
    for (const r of routes) {
      if (matchPath(router.path, r.pattern)) return r.component
    }
    return Dashboard
  })

  // The dev backend is rebuilt and restarted by air, so the very first request
  // (and any request during a rebuild) can briefly fail while it rebinds. Retry
  // a few times before surfacing an error instead of showing a spurious toast.
  async function sessionWithRetry(attempts = 6) {
    for (let i = 0; ; i++) {
      try {
        return await api.session()
      } catch (e) {
        if (i >= attempts - 1) throw e
        await new Promise((r) => setTimeout(r, 500))
      }
    }
  }

  async function bootstrap() {
    try {
      const session = await sessionWithRetry()
      app.local = session.local
      app.host = session.host
      app.needsPin = session.needsPin
      app.authenticated = session.authenticated
      if (session.authenticated) {
        app.settings = await api.settings()
      }
    } catch (e) {
      app.toast((e as Error).message, 'error')
    } finally {
      app.ready = true
    }
  }

  // Fire-and-forget: bootstrap sets app.ready when the session is resolved.
  void bootstrap()
</script>

{#if !app.ready}
  <div class="grid min-h-full place-items-center">
    <div class="animate-pulse text-slate-400">Starting Context Forge…</div>
  </div>
{:else if app.needsPin && !app.authenticated}
  <Lock />
{:else}
  <div class="mx-auto flex min-h-full w-full max-w-[1400px] gap-6 p-4 lg:p-6">
    <!-- Sidebar -->
    <aside
      class="card fixed inset-y-4 left-4 z-40 flex w-64 flex-col gap-6 p-5 transition-transform lg:static lg:translate-x-0 {menuOpen
        ? 'translate-x-0'
        : '-translate-x-[120%]'}"
    >
      <div class="flex items-center gap-3">
        <img src="/logo.svg" alt="" class="h-10 w-10" />
        <div>
          <div class="font-semibold leading-tight">Context Forge</div>
          <div class="text-xs text-slate-400">local dev studio</div>
        </div>
      </div>

      <nav class="flex flex-1 flex-col gap-1">
        {#each nav as item (item.href)}
          {@const active = item.href === '/' ? router.path === '/' : matchPath(router.path, item.href) !== null}
          <Link
            href={item.href}
            class="nav-link"
            aria-current={active ? 'page' : undefined}
            onclick={() => (menuOpen = false)}
          >
            <span class="w-5 text-center">{item.icon}</span>
            <span>{item.label}</span>
          </Link>
        {/each}
      </nav>

      <div class="space-y-3 border-t border-slate-700/40 pt-4 text-xs text-slate-400">
        <div class="flex items-center gap-2">
          <span class="h-2 w-2 rounded-full {app.local ? 'bg-emerald-400' : 'bg-amber-400'}"></span>
          {app.local ? 'Localhost only' : `Network: ${app.host}`}
        </div>
        <div class="flex items-center justify-between gap-2">
          <span>Theme</span>
          <div class="seg" role="group" aria-label="Theme">
            {#each themeModes as m (m.value)}
              <button
                type="button"
                aria-pressed={theme.mode === m.value}
                onclick={() => theme.set(m.value)}
                title={m.label}
              >
                {m.label}
              </button>
            {/each}
          </div>
        </div>
        <button
          class="btn btn-ghost w-full justify-center text-xs"
          onclick={() => api.logout().then(() => location.reload())}
        >
          Lock session
        </button>
      </div>
    </aside>

    {#if menuOpen}
      <div
        class="fixed inset-0 z-30 bg-black/50 lg:hidden"
        onclick={() => (menuOpen = false)}
        role="presentation"
      ></div>
    {/if}

    <!-- Main -->
    <main class="min-w-0 flex-1">
      <header class="mb-5 flex items-center gap-3 lg:hidden">
        <button class="btn btn-ghost" onclick={() => (menuOpen = true)} aria-label="Open menu">☰</button>
        <span class="font-semibold">Context Forge</span>
      </header>
      <Page />
    </main>
  </div>
{/if}

<Toasts />
