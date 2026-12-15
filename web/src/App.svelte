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
  import * as Tooltip from '$lib/components/ui/tooltip'
  import { Button } from '$lib/components/ui/button'
  import { Separator } from '$lib/components/ui/separator'

  import LayoutDashboard from '@lucide/svelte/icons/layout-dashboard'
  import Library from '@lucide/svelte/icons/library'
  import MessagesSquare from '@lucide/svelte/icons/messages-square'
  import PenLine from '@lucide/svelte/icons/pen-line'
  import ArrowLeftRight from '@lucide/svelte/icons/arrow-left-right'
  import Gauge from '@lucide/svelte/icons/gauge'
  import Boxes from '@lucide/svelte/icons/boxes'
  import Plug from '@lucide/svelte/icons/plug'
  import Sparkles from '@lucide/svelte/icons/sparkles'
  import ScrollText from '@lucide/svelte/icons/scroll-text'
  import SettingsIcon from '@lucide/svelte/icons/settings'
  import Menu from '@lucide/svelte/icons/menu'
  import PanelLeftClose from '@lucide/svelte/icons/panel-left-close'
  import PanelLeftOpen from '@lucide/svelte/icons/panel-left-open'
  import LogOut from '@lucide/svelte/icons/log-out'

  import Dashboard from './routes/Dashboard.svelte'
  import Knowledge from './routes/Knowledge.svelte'
  import Questions from './routes/Questions.svelte'
  import Rewrite from './routes/Rewrite.svelte'
  import Integrations from './routes/Integrations.svelte'
  import Inventory from './routes/Inventory.svelte'
  import Progress from './routes/Progress.svelte'
  import Prompt from './routes/Prompt.svelte'
  import Skills from './routes/Skills.svelte'
  import Audit from './routes/Audit.svelte'
  import Settings from './routes/Settings.svelte'

  // Navigation is grouped so the rail reads as labelled tabs instead of one
  // undifferentiated list. Every entry is also a real route (see `routes`).
  type NavIcon = Component<{ class?: string }>
  type NavItem = { href: string; label: string; icon: NavIcon }

  const navGroups: { label: string; items: NavItem[] }[] = [
    {
      label: 'Overview',
      items: [{ href: '/', label: 'Dashboard', icon: LayoutDashboard }]
    },
    {
      label: 'Knowledge',
      items: [
        { href: '/knowledge', label: 'Knowledge', icon: Library },
        { href: '/questions', label: 'Questions', icon: MessagesSquare }
      ]
    },
    {
      label: 'Workbench',
      items: [
        { href: '/prompt', label: 'Analyze & Prompt', icon: PenLine },
        { href: '/rewrite', label: 'Re-write to', icon: ArrowLeftRight },
        { href: '/progress', label: 'Progress', icon: Gauge },
        { href: '/inventory', label: 'Inventory', icon: Boxes }
      ]
    },
    {
      label: 'Tooling',
      items: [
        { href: '/integrations', label: 'Integrations', icon: Plug },
        { href: '/skills', label: 'Skills', icon: Sparkles }
      ]
    },
    {
      label: 'System',
      items: [
        { href: '/audit', label: 'Audit', icon: ScrollText },
        { href: '/settings', label: 'Settings', icon: SettingsIcon }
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
    { pattern: '/inventory', component: Inventory },
    { pattern: '/progress', component: Progress },
    { pattern: '/prompt', component: Prompt },
    { pattern: '/skills', component: Skills },
    { pattern: '/audit', component: Audit },
    { pattern: '/settings', component: Settings }
  ]

  const themeModes: { value: ThemeMode; label: string }[] = [
    { value: 'system', label: 'System' },
    { value: 'light', label: 'Light' },
    { value: 'dark', label: 'Dark' }
  ]

  const COLLAPSE_KEY = 'ctxforge-sidebar-collapsed'
  const SCROLL_KEY = 'ctxforge-sidebar-scroll'

  let menuOpen = $state(false)
  // Sidebar collapsed = icon-only rail. Remembered across reloads.
  let collapsed = $state(readStored(COLLAPSE_KEY) === '1')
  // The scrollable <nav>; its offset is remembered so a hard refresh (or a
  // navigation) returns the rail to where the user left it.
  let navEl = $state<HTMLElement | null>(null)

  function readStored(key: string): string | null {
    try {
      return typeof localStorage !== 'undefined' ? localStorage.getItem(key) : null
    } catch {
      return null
    }
  }

  function toggleCollapsed(): void {
    collapsed = !collapsed
    try {
      localStorage.setItem(COLLAPSE_KEY, collapsed ? '1' : '0')
    } catch {
      /* storage disabled */
    }
  }

  function onNavScroll(): void {
    if (!navEl) return
    try {
      sessionStorage.setItem(SCROLL_KEY, String(navEl.scrollTop))
    } catch {
      /* storage disabled */
    }
  }

  // Restore the rail's scroll offset once the <nav> exists. The element is not
  // recreated on navigation, so this also preserves the offset between routes.
  $effect(() => {
    if (!navEl) return
    try {
      const saved = Number(sessionStorage.getItem(SCROLL_KEY) ?? '0')
      if (saved > 0) navEl.scrollTop = saved
    } catch {
      /* storage disabled */
    }
  })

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

  // Settings is a sectioned config page with its own in-page index, so it uses
  // the full content width instead of the readable prose width other pages use.
  let wide = $derived(router.path === '/settings')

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
    <!-- Sidebar: a real full-height column (drawer on mobile, pinned on desktop).
         On desktop it can collapse to an icon-only rail. -->
    <aside
      class="sidebar fixed inset-y-0 left-0 z-40 flex w-64 shrink-0 flex-col transition-[transform,width] duration-200 lg:sticky lg:top-0 lg:h-screen lg:translate-x-0 {collapsed
        ? 'lg:w-[4.75rem]'
        : 'lg:w-64'} {menuOpen ? 'translate-x-0' : '-translate-x-full'}"
      aria-label="Sidebar"
    >
      <div class="flex items-center gap-2 px-3 py-4 {collapsed ? 'lg:justify-center lg:px-2' : ''}">
        <img src="/logo.svg" alt="" class="h-9 w-9 shrink-0" />
        <div class="min-w-0 flex-1 {collapsed ? 'lg:hidden' : ''}">
          <div class="truncate font-semibold leading-tight">Context Forge</div>
          <div class="text-xs text-muted-foreground">local dev studio</div>
        </div>
        <Button
          variant="ghost"
          size="icon"
          class="hidden shrink-0 lg:inline-flex"
          aria-label={collapsed ? 'Expand sidebar' : 'Collapse sidebar'}
          onclick={toggleCollapsed}
        >
          {#if collapsed}
            <PanelLeftOpen class="size-4" />
          {:else}
            <PanelLeftClose class="size-4" />
          {/if}
        </Button>
      </div>

      <nav
        bind:this={navEl}
        onscroll={onNavScroll}
        class="flex-1 space-y-5 overflow-y-auto px-3 pb-4"
        aria-label="Primary"
      >
        <Tooltip.Provider>
          {#each navGroups as group (group.label)}
            <div>
              {#if collapsed}
                <div class="nav-section lg:hidden">{group.label}</div>
                <Separator class="mx-1 hidden lg:block" />
              {:else}
                <div class="nav-section">{group.label}</div>
              {/if}
              <div class="space-y-1">
                {#each group.items as item (item.href)}
                  {@const active = item.href === '/' ? router.path === '/' : matchPath(router.path, item.href) !== null}
                  {@const Icon = item.icon}
                  <Tooltip.Root disabled={!collapsed}>
                    <Tooltip.Trigger tabindex={-1}>
                      {#snippet child({ props })}
                        <span {...props} class="block">
                          <Link
                            href={item.href}
                            class="nav-link {collapsed ? 'lg:justify-center lg:px-0' : ''}"
                            aria-current={active ? 'page' : undefined}
                            onclick={() => (menuOpen = false)}
                          >
                            <Icon class="size-[18px] shrink-0" />
                            <span class="truncate {collapsed ? 'lg:hidden' : ''}">{item.label}</span>
                          </Link>
                        </span>
                      {/snippet}
                    </Tooltip.Trigger>
                    <Tooltip.Content side="right" sideOffset={10}>{item.label}</Tooltip.Content>
                  </Tooltip.Root>
                {/each}
              </div>
            </div>
          {/each}
        </Tooltip.Provider>
      </nav>

      <div class="space-y-3 border-t border-border px-3 py-4 text-xs text-muted-foreground">
        {#if !app.local}
          <!-- Local is the norm, so it is not stated. Binding to a network is
               the exceptional case and stays visible, since it changes who can
               reach the server. -->
          <div class="flex items-center gap-2 {collapsed ? 'lg:justify-center' : ''}">
            <span class="h-2 w-2 shrink-0 rounded-full bg-current text-warn"></span>
            <span class="truncate {collapsed ? 'lg:hidden' : ''}">Network: {app.host}</span>
          </div>
        {/if}
        <div class="flex items-center justify-between gap-2 {collapsed ? 'lg:justify-center' : ''}">
          <span class={collapsed ? 'lg:hidden' : ''}>Theme</span>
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
        <Button variant="ghost" size="sm" class="w-full" onclick={() => api.logout().then(() => location.reload())}>
          <LogOut class="size-4" />
          <span class={collapsed ? 'lg:hidden' : ''}>Lock session</span>
        </Button>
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
        class="relative sticky top-0 z-20 flex items-center gap-3 border-b border-border bg-[var(--surface-2)]/80 px-4 py-3 backdrop-blur lg:px-8"
      >
        <span class="lg:hidden">
          <Button variant="ghost" size="icon" aria-label="Open menu" onclick={() => (menuOpen = true)}>
            <Menu class="size-5" />
          </Button>
        </span>
        <nav class="flex items-center gap-2 text-sm" aria-label="Breadcrumb">
          <span class="font-semibold lg:hidden">Context Forge</span>
          <span class="hidden text-slate-400 lg:inline">Context Forge</span>
          <span class="hidden text-slate-600 lg:inline">/</span>
          <span class="hidden font-medium lg:inline">{activeLabel}</span>
        </nav>
        <!-- Page-load indicator: a fixed blue bar pinned to the header edge that
             slides while any page request is in flight. -->
        {#if app.loading > 0}
          <div class="loading-bar" role="progressbar" aria-label="Loading">
            <span></span>
          </div>
        {/if}
      </header>
      <main class="mx-auto w-full flex-1 px-4 py-6 lg:px-8 lg:py-8 {wide ? 'max-w-[1500px]' : 'max-w-[1100px]'}">
        <Page />
      </main>
    </div>
  </div>
{/if}

<Toasts />
