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

  // Navigation is grouped so the rail reads as labelled tabs instead of one
  // undifferentiated list. Every entry is also a real route (see `routes`).
  type NavItem = { href: string; label: string; icon: string }

  const navGroups: { label: string; items: NavItem[] }[] = [
    {
      label: 'Overview',
      items: [{ href: '/', label: 'Dashboard', icon: '◎' }]
    },
    {
      label: 'Knowledge',
      items: [
        { href: '/knowledge', label: 'Knowledge', icon: '❐' },
        { href: '/questions', label: 'Questions', icon: '❓' }
      ]
    },
    {
      label: 'Workbench',
      items: [
        { href: '/analyze', label: 'Analyze', icon: '⚡' },
        { href: '/prompt', label: 'Prompt', icon: '✎' },
        { href: '/rewrite', label: 'Re-write to', icon: '⇄' },
        { href: '/progress', label: 'Progress', icon: '▤' }
      ]
    },
    {
      label: 'Tooling',
      items: [
        { href: '/integrations', label: 'Integrations', icon: '⇆' },
        { href: '/skills', label: 'Skills', icon: '✦' }
      ]
    },
    {
      label: 'System',
      items: [
        { href: '/audit', label: 'Audit', icon: '▦' },
        { href: '/settings', label: 'Settings', icon: '⚙' }
      ]
    }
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

  // Label of the active tab, shown as a breadcrumb in the content header.
  let activeLabel = $derived.by(() => {
    for (const group of navGroups) {
      for (const item of group.items) {
        const hit = item.href === '/' ? router.path === '/' : matchPath(router.path, item.href)
        if (hit) return item.label
      }
    }
    return 'Dashboard'
  })

  async function bootstrap() {
    try {
      const session = await api.session()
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
  <div class="flex min-h-screen">
    <!-- Sidebar: a real full-height column (drawer on mobile, pinned on desktop). -->
    <aside
      class="sidebar fixed inset-y-0 left-0 z-40 flex w-64 shrink-0 flex-col transition-transform lg:sticky lg:top-0 lg:h-screen lg:translate-x-0 {menuOpen
        ? 'translate-x-0'
        : '-translate-x-full'}"
    >
      <div class="flex items-center gap-3 px-5 py-5">
        <img src="/logo.svg" alt="" class="h-10 w-10" />
        <div class="min-w-0">
          <div class="truncate font-semibold leading-tight">Context Forge</div>
          <div class="text-xs text-slate-400">local dev studio</div>
        </div>
      </div>

      <nav class="flex-1 space-y-5 overflow-y-auto px-3 pb-4" aria-label="Primary">
        {#each navGroups as group (group.label)}
          <div>
            <div class="nav-section">{group.label}</div>
            <div class="space-y-1">
              {#each group.items as item (item.href)}
                {@const active = item.href === '/'
                  ? router.path === '/'
                  : matchPath(router.path, item.href) !== null}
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
            </div>
          </div>
        {/each}
      </nav>

      <div class="space-y-3 border-t border-[var(--border)] px-4 py-4 text-xs text-slate-400">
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

    <!-- Content column: its own scroll, a sticky breadcrumb and a readable width. -->
    <div class="flex min-w-0 flex-1 flex-col">
      <header
        class="sticky top-0 z-20 flex items-center gap-3 border-b border-[var(--border)] bg-[var(--surface-2)]/80 px-4 py-3 backdrop-blur lg:px-8"
      >
        <button
          class="btn btn-ghost lg:hidden"
          onclick={() => (menuOpen = true)}
          aria-label="Open menu"
        >
          ☰
        </button>
        <nav class="flex items-center gap-2 text-sm" aria-label="Breadcrumb">
          <span class="font-semibold lg:hidden">Context Forge</span>
          <span class="hidden text-slate-400 lg:inline">Context Forge</span>
          <span class="hidden text-slate-600 lg:inline">/</span>
          <span class="hidden font-medium lg:inline">{activeLabel}</span>
        </nav>
      </header>
      <main class="mx-auto w-full max-w-[1100px] flex-1 px-4 py-6 lg:px-8 lg:py-8">
        <Page />
      </main>
    </div>
  </div>
{/if}

<Toasts />
