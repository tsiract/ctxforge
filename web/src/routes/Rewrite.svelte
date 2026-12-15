<script lang="ts">
  import { api, clearRequestCache } from '../lib/api'
  import { app } from '../lib/app.svelte'
  import { router, navigate } from '../lib/router.svelte'
  import type { RewriteCard, RewriteImage, RewriteView } from '../lib/types'
  import { SvelteURLSearchParams } from 'svelte/reactivity'
  import InfoTooltip from '../components/InfoTooltip.svelte'
  import Link from '../components/Link.svelte'
  import { Button } from '$lib/components/ui/button'
  import { Badge } from '$lib/components/ui/badge'
  import * as Card from '$lib/components/ui/card'
  import * as Tabs from '$lib/components/ui/tabs'
  import * as Dialog from '$lib/components/ui/dialog'

  import Sparkles from '@lucide/svelte/icons/sparkles'
  import Gauge from '@lucide/svelte/icons/gauge'
  import ListChecks from '@lucide/svelte/icons/list-checks'
  import ArrowRight from '@lucide/svelte/icons/arrow-right'
  import CircleCheck from '@lucide/svelte/icons/circle-check'
  import TriangleAlert from '@lucide/svelte/icons/triangle-alert'

  // Re-write to: ctxforge reads the facts it already extracted and gives one
  // verdict — rewrite the best-fit area, or improve in place when the project
  // is already optimized. It never proposes a downgrade and rewrites no code:
  // the board records a plan the user drives, and the recreated project lands
  // in a new folder while the source is left untouched.
  let data = $state<RewriteView>({
    suggestion: {
      source: [],
      offers: [],
      blocked: [],
      recommendation: { verdict: 'unknown', rationale: '', alternatives: [], improvements: [] }
    },
    catalog: [],
    board: { project: '', columns: [] },
    plan: [],
    agents: [],
    defaultAgent: '',
    ticketWarning: false,
    columns: []
  })
  let loading = $state(true)
  let busy = $state('')
  let dragging = $state('')

  // New ticket modal.
  let ticketOpen = $state(false)
  let ticketTitle = $state('')
  let ticketArea = $state('')
  let ticketNote = $state('')

  // Reopen modal: a Done ticket moved back to In Progress needs a reason.
  let reopenOpen = $state(false)
  let reopenFor = $state('')
  let reopenComment = $state('')
  let reopenImages = $state<RewriteImage[]>([])
  let reopenBusy = $state(false)

  // The active tab lives in the URL (?tab=) so it is linkable and survives a
  // hard refresh; back/forward re-reads the query instead of losing it.
  const TABS = ['recommendation', 'board', 'plan']
  let tab = $derived.by(() => {
    const t = new SvelteURLSearchParams(router.search).get('tab') ?? 'recommendation'
    return TABS.includes(t) ? t : 'recommendation'
  })

  function setTab(value: string) {
    const p = new SvelteURLSearchParams(router.search)
    if (value === 'recommendation') p.delete('tab')
    else p.set('tab', value)
    const qs = p.toString()
    navigate('/rewrite' + (qs ? `?${qs}` : ''))
  }

  let rec = $derived(data.suggestion.recommendation)
  let onBoard = $derived(new Set(data.board.columns.flatMap((c) => c.cards.map((card) => card.target ?? card.id))))
  let todoCards = $derived(data.board.columns.find((c) => c.id === 'todo')?.cards ?? [])
  let inProgress = $derived(data.board.columns.find((c) => c.id === 'doing')?.cards ?? [])
  let boardCount = $derived(data.board.columns.reduce((n, c) => n + c.cards.length, 0))

  let verdictLabel = $derived(
    rec.verdict === 'rewrite'
      ? 'Rewrite recommended'
      : rec.verdict === 'improvement'
        ? 'Improve in place'
        : 'Needs more signal'
  )
  let verdictVariant = $derived<'default' | 'success' | 'outline'>(
    rec.verdict === 'rewrite' ? 'default' : rec.verdict === 'improvement' ? 'success' : 'outline'
  )

  // The agent the scheduler runs tickets with, resolved from the AI way mapped
  // to "rewrite" in Settings (the API returns it as defaultAgent).
  let agentLabel = $derived(data.agents.find((a) => a.id === data.defaultAgent)?.label ?? data.defaultAgent)

  function targetInfo(id: string) {
    return data.catalog.find((t) => t.id === id) ?? { id, label: id, area: '', level: 0 }
  }

  function cardLabel(card: RewriteCard): string {
    if (card.title) return card.title
    return targetInfo(card.target ?? '').label
  }

  function cardArea(card: RewriteCard): string {
    return card.area || targetInfo(card.target ?? '').area
  }

  // A curated card shows its tier; a user ticket has none.
  function cardTier(card: RewriteCard): number | null {
    if (!card.target) return null
    const t = data.catalog.find((x) => x.id === card.target)
    return t ? t.level : null
  }

  let reopenLabel = $derived.by(() => {
    for (const col of data.board.columns) {
      const card = col.cards.find((c) => c.id === reopenFor)
      if (card) return cardLabel(card)
    }
    return reopenFor
  })

  async function load() {
    loading = true
    try {
      data = await api.rewrite()
    } catch (e) {
      app.toast((e as Error).message, 'error')
    } finally {
      loading = false
    }
  }
  void load()

  // Recompute the warning from the returned board so it hides the moment the
  // last curated ticket reaches Done.
  function hasOpenCurated(board: RewriteView['board']): boolean {
    return board.columns.some((col) => col.id !== 'done' && col.cards.some((card) => !card.custom))
  }

  async function addCard(target: string) {
    busy = 'add:' + target
    try {
      const res = await api.addRewriteCard({ target })
      data = { ...data, board: res.board, plan: res.plan, ticketWarning: hasOpenCurated(res.board) }
      app.toast(`${targetInfo(target).label} added to Evaluate`, 'success')
      setTab('board')
    } catch (e) {
      app.toast((e as Error).message, 'error')
    } finally {
      busy = ''
    }
  }

  async function createTicket() {
    if (!ticketTitle.trim()) return
    busy = 'ticket'
    try {
      const res = await api.addRewriteTicket({ title: ticketTitle, area: ticketArea, note: ticketNote })
      data = { ...data, board: res.board, plan: res.plan, ticketWarning: hasOpenCurated(res.board) }
      app.toast(`Created ${res.id} in Evaluate`, 'success')
      ticketTitle = ''
      ticketArea = ''
      ticketNote = ''
      ticketOpen = false
    } catch (e) {
      app.toast((e as Error).message, 'error')
    } finally {
      busy = ''
    }
  }

  // The only user move: Evaluate -> Todo. Everything after is the scheduler's.
  async function moveToTodo(id: string) {
    busy = 'move:' + id
    try {
      const res = await api.moveRewriteCard(id, 'todo')
      data = { ...data, board: res.board, plan: res.plan }
    } catch (e) {
      app.toast((e as Error).message, 'error')
    } finally {
      busy = ''
    }
  }

  async function removeCard(id: string) {
    busy = 'remove:' + id
    try {
      const res = await api.removeRewriteCard(id)
      data = { ...data, board: res.board, plan: res.plan, ticketWarning: hasOpenCurated(res.board) }
      app.toast('Removed from the board', 'success')
    } catch (e) {
      app.toast((e as Error).message, 'error')
    } finally {
      busy = ''
    }
  }

  function startReopen(id: string) {
    reopenFor = id
    reopenComment = ''
    reopenImages = []
    reopenOpen = true
  }

  async function onReopenFiles(e: Event) {
    const input = e.currentTarget as HTMLInputElement
    const files = Array.from(input.files ?? [])
    reopenImages = []
    for (const file of files) {
      reopenImages = [...reopenImages, { name: file.name, data: await readDataURL(file) }]
    }
  }

  function readDataURL(file: File): Promise<string> {
    return new Promise((resolve, reject) => {
      const reader = new FileReader()
      reader.onload = () => {
        const result = reader.result
        resolve(typeof result === 'string' ? result : '')
      }
      reader.onerror = () => reject(reader.error ?? new Error('could not read the image'))
      reader.readAsDataURL(file)
    })
  }

  async function submitReopen() {
    if (!reopenComment.trim()) {
      app.toast('A reopen needs a comment explaining the problem', 'error')
      return
    }
    reopenBusy = true
    try {
      const res = await api.reopenRewriteCard(reopenFor, { comment: reopenComment, images: reopenImages })
      data = { ...data, board: res.board, plan: res.plan }
      app.toast('Reopened into In Progress', 'success')
      reopenOpen = false
    } catch (e) {
      app.toast((e as Error).message, 'error')
    } finally {
      reopenBusy = false
    }
  }

  // Drag is only meaningful from Evaluate to Todo; a drop anywhere else is
  // refused, because a user may not move a ticket the AI owns.
  function drop(column: string) {
    const id = dragging
    dragging = ''
    if (!id || column !== 'todo') return
    void moveToTodo(id)
  }
</script>

<div class="space-y-6">
  <header class="flex flex-wrap items-center justify-between gap-3">
    <div class="flex items-center gap-1.5">
      <h1 class="text-2xl font-semibold">Re-write to</h1>
      <InfoTooltip
        text="Context Forge reads the facts it already extracted and gives one verdict: rewrite the best-fit area into a more optimized stack, or improve in place when the project is already optimized. It plans and executes no code, and recreates the project into a new folder — the source is never edited."
      />
      {#if data.defaultAgent}
        <Link
          href="/settings"
          class="ml-1 text-xs text-muted-foreground underline-offset-2 hover:text-foreground hover:underline"
          title="Change the AI way in Settings"
        >
          Scheduler runs with <strong class="font-medium">{agentLabel}</strong>
        </Link>
      {/if}
    </div>
    <Button
      variant="ghost"
      size="sm"
      onclick={() => {
        clearRequestCache()
        void load()
      }}
      disabled={loading}
    >
      Refresh
    </Button>
  </header>

  {#if loading}
    <Card.Root>
      <Card.Content class="p-6 text-muted-foreground">Reading project facts…</Card.Content>
    </Card.Root>
  {:else}
    <Tabs.Root value={tab} onValueChange={setTab}>
      <Tabs.List class="w-full overflow-x-auto">
        <Tabs.Trigger value="recommendation">
          <Sparkles class="size-4" /> Recommendation
        </Tabs.Trigger>
        <Tabs.Trigger value="board">
          <Gauge class="size-4" /> Ticket board
          {#if boardCount}<Badge variant="secondary" class="ml-0.5 px-1.5 py-0 text-[10px]">{boardCount}</Badge>{/if}
        </Tabs.Trigger>
        <Tabs.Trigger value="plan">
          <ListChecks class="size-4" /> Plan
          {#if data.plan.length}<Badge variant="secondary" class="ml-0.5 px-1.5 py-0 text-[10px]">
              {data.plan.length}
            </Badge>{/if}
        </Tabs.Trigger>
      </Tabs.List>

      <!-- Recommendation: the brain's single verdict, derived from the analysis. -->
      <Tabs.Content value="recommendation" class="mt-4 space-y-4">
        <Card.Root>
          <Card.Header>
            <div class="flex flex-wrap items-center gap-2">
              <Badge variant={verdictVariant}>{verdictLabel}</Badge>
              <Card.Title class="text-base capitalize">
                {rec.verdict === 'rewrite'
                  ? rec.area
                  : rec.verdict === 'improvement'
                    ? 'No rewrite needed'
                    : 'Nothing to recommend yet'}
              </Card.Title>
              <InfoTooltip text={rec.rationale} />
            </div>
          </Card.Header>
          <Card.Content class="space-y-4 pt-0">
            {#if rec.verdict === 'rewrite' && rec.target}
              <div class="flex flex-wrap items-center gap-x-3 gap-y-2">
                <span class="chip">{rec.from}</span>
                <ArrowRight class="size-4 text-muted-foreground" />
                <span class="chip chip-success">{rec.target.label}</span>
                <span class="text-xs text-muted-foreground">
                  tier {rec.target.level} · {rec.target.language} · {rec.target.toolchain}
                </span>
                {#if rec.target.tradeoffs.length}
                  <InfoTooltip text={'Tradeoffs — ' + rec.target.tradeoffs.join(' · ')} />
                {/if}
              </div>
              <ul class="grid gap-2 sm:grid-cols-2">
                {#each rec.target.strengths as str (str)}
                  <li class="flex items-start gap-2 text-sm">
                    <CircleCheck class="mt-0.5 size-4 shrink-0 text-success" />
                    <span>{str}</span>
                  </li>
                {/each}
              </ul>
              <div class="flex flex-wrap items-center gap-2">
                {#if onBoard.has(rec.target.id)}
                  <Badge variant="success"><CircleCheck class="size-3.5" /> On the board</Badge>
                {:else}
                  <Button size="sm" onclick={() => addCard(rec.target!.id)} disabled={busy === 'add:' + rec.target.id}>
                    {busy === 'add:' + rec.target.id ? 'Planning…' : 'Plan this rewrite'}
                  </Button>
                {/if}
                <Button variant="ghost" size="sm" onclick={() => setTab('board')}>View board</Button>
                <a class="text-xs text-primary underline" href={rec.target.docs} target="_blank" rel="noreferrer">
                  docs
                </a>
              </div>
            {:else if rec.verdict === 'improvement'}
              <ul class="space-y-2">
                {#each rec.improvements as imp (imp.title)}
                  <li class="flex items-center gap-3 rounded-lg border border-border p-3">
                    <Sparkles class="size-4 shrink-0 text-primary" />
                    <span class="min-w-0 flex-1 font-medium">{imp.title}</span>
                    <InfoTooltip text={imp.detail} />
                    {#if imp.target}
                      {#if onBoard.has(imp.target.id)}
                        <Badge variant="success">On the board</Badge>
                      {:else}
                        <Button
                          variant="outline"
                          size="sm"
                          onclick={() => addCard(imp.target!.id)}
                          disabled={busy === 'add:' + imp.target.id}
                        >
                          Plan
                        </Button>
                      {/if}
                    {/if}
                  </li>
                {/each}
              </ul>
            {:else}
              <p class="text-sm text-muted-foreground">
                Add source files or run extraction, then refresh — the recommendation is derived from the extracted
                facts.
              </p>
            {/if}
          </Card.Content>
        </Card.Root>

        <!-- Detected stack -->
        <Card.Root>
          <Card.Header>
            <div class="flex items-center gap-2">
              <Card.Title class="text-base">Detected stack</Card.Title>
              <InfoTooltip text="What extraction recognized, by area." />
            </div>
          </Card.Header>
          <Card.Content class="flex flex-wrap gap-2 pt-0">
            {#if data.suggestion.source.length}
              {#each data.suggestion.source as s (s.area)}
                <Badge variant="secondary"><span class="capitalize">{s.area}</span>: {s.stack} · tier {s.tier}</Badge>
              {/each}
            {:else}
              <span class="text-sm text-muted-foreground">No stack recognized in this project.</span>
            {/if}
          </Card.Content>
        </Card.Root>

        <!-- Service decisions from the inventory: the replacements the user
             chose, carried into the hand-off brief when a ticket is picked up. -->
        {#if (data.inventory ?? []).some((e) => e.note || e.replacement)}
          <Card.Root>
            <Card.Header>
              <div class="flex items-center gap-2">
                <Card.Title class="text-base">Service decisions</Card.Title>
                <InfoTooltip
                  text="Third-party services and the replacement you chose — honoured by the hand-off brief."
                />
                <Link href="/inventory" class="ml-auto text-xs text-brand-500 hover:underline">Manage</Link>
              </div>
            </Card.Header>
            <Card.Content class="space-y-2 pt-0">
              {#each (data.inventory ?? []).filter((e) => e.note || e.replacement) as e (e.id)}
                <div class="flex flex-wrap items-center gap-2 rounded-lg border border-border p-3 text-sm">
                  <span class="font-medium">{e.service}</span>
                  {#if e.replacement}
                    <ArrowRight class="size-3.5 text-muted-foreground" />
                    <span>{e.replacement}</span>
                  {/if}
                  {#if e.note}<InfoTooltip text={e.note} />{/if}
                </div>
              {/each}
            </Card.Content>
          </Card.Root>
        {/if}

        <!-- Alternative targets: browsable, but never the lead. -->
        {#if rec.alternatives.length}
          <details class="rounded-xl border border-border">
            <summary class="cursor-pointer select-none px-4 py-3 text-sm font-medium">
              Browse {rec.alternatives.length} other target{rec.alternatives.length === 1 ? '' : 's'}
            </summary>
            <ul class="divide-y divide-border border-t border-border">
              {#each rec.alternatives as o (o.target.id)}
                <li class="flex flex-wrap items-center gap-x-3 gap-y-2 px-4 py-2.5">
                  <span class="font-medium">{o.target.label}</span>
                  <Badge variant={o.upgrade ? 'success' : 'outline'}>
                    {o.upgrade ? 'upgrade' : 'adds ' + o.target.area}
                  </Badge>
                  <span class="text-xs text-muted-foreground capitalize">
                    {o.target.area} · {o.target.language} · tier {o.target.level}
                  </span>
                  <InfoTooltip text={o.reason} />
                  <div class="ml-auto flex items-center gap-2">
                    {#if onBoard.has(o.target.id)}
                      <Badge variant="success">On the board</Badge>
                    {:else}
                      <Button
                        variant="outline"
                        size="sm"
                        onclick={() => addCard(o.target.id)}
                        disabled={busy === 'add:' + o.target.id}
                      >
                        Plan
                      </Button>
                    {/if}
                    <a class="text-xs text-primary underline" href={o.target.docs} target="_blank" rel="noreferrer">
                      docs
                    </a>
                  </div>
                </li>
              {/each}
            </ul>
          </details>
        {/if}

        <!-- Not offered: reported, never hidden, so the no-downgrade rule is visible. -->
        {#if data.suggestion.blocked.length}
          <details class="rounded-xl border border-border">
            <summary class="cursor-pointer select-none px-4 py-3 text-sm font-medium">
              Not offered ({data.suggestion.blocked.length}) — already met or beaten
            </summary>
            <ul class="divide-y divide-border border-t border-border">
              {#each data.suggestion.blocked as b (b.target.id)}
                <li class="flex flex-wrap items-center gap-x-3 gap-y-1 px-4 py-2.5 text-sm">
                  <Badge variant="outline">{b.target.label}</Badge>
                  <span class="text-xs text-muted-foreground capitalize">{b.target.area} · tier {b.target.level}</span>
                  <InfoTooltip text={b.reason} />
                </li>
              {/each}
            </ul>
          </details>
        {/if}
      </Tabs.Content>

      <!-- Ticket board -->
      <Tabs.Content value="board" class="mt-4 space-y-4">
        <div class="flex flex-wrap items-center justify-between gap-2">
          <div class="flex items-center gap-1.5">
            <h2 class="text-sm font-semibold tracking-wide text-muted-foreground uppercase">Ticket board</h2>
            <InfoTooltip
              text="Move a ticket from Evaluate to Todo to hand it to the scheduler; it then drives analysis → implement → verification → (for a front-end ticket) e2e to Done. Reopening a Done ticket needs a reason."
            />
          </div>
          <Dialog.Root bind:open={ticketOpen}>
            <Dialog.Trigger>
              {#snippet child({ props })}
                <Button {...props} size="sm" variant="outline">Create ticket</Button>
              {/snippet}
            </Dialog.Trigger>
            <Dialog.Content class="sm:max-w-lg">
              <Dialog.Title>Create a ticket</Dialog.Title>
              <Dialog.Description>
                A ticket names work of its own. A front-end ticket gets an e2e stage with screenshots.
              </Dialog.Description>
              {#if data.ticketWarning}
                <p class="flex items-start gap-2 rounded-lg border callout-warn p-3 text-xs">
                  <TriangleAlert class="mt-0.5 size-4 shrink-0 text-warn" />
                  Adding a ticket while a planned one is still open can alter the original rewriting plan.
                </p>
              {/if}
              
              <div class="space-y-4 py-2">
                <label class="block space-y-1.5">
                  <span class="text-xs font-semibold uppercase tracking-wide text-slate-400">Ticket title <span class="text-danger">*</span></span>
                  <input class="field" placeholder="e.g. Migrate authentication to JWT" bind:value={ticketTitle} />
                </label>
                
                <label class="block space-y-1.5">
                  <span class="text-xs font-semibold uppercase tracking-wide text-slate-400">Area</span>
                  <select class="field" bind:value={ticketArea}>
                    <option value="">Select an area (optional)</option>
                    <option value="backend">backend</option>
                    <option value="data">data</option>
                    <option value="frontend">frontend</option>
                    <option value="mobile">mobile</option>
                    <option value="edge">edge</option>
                    <option value="desktop">desktop</option>
                  </select>
                </label>
                
                <label class="block space-y-1.5">
                  <span class="text-xs font-semibold uppercase tracking-wide text-slate-400">Detail</span>
                  <textarea class="field" rows="3" placeholder="Additional context or requirements (optional)" bind:value={ticketNote}></textarea>
                </label>
              </div>

              <footer class="mt-2 flex justify-end gap-2">
                <Dialog.Close>
                  {#snippet child({ props })}<Button {...props} variant="outline">Cancel</Button>{/snippet}
                </Dialog.Close>
                <Button onclick={createTicket} disabled={busy === 'ticket' || !ticketTitle.trim()}>
                  {busy === 'ticket' ? 'Creating…' : 'Create ticket'}
                </Button>
              </footer>
            </Dialog.Content>
          </Dialog.Root>
        </div>

        {#if todoCards.length > 0}
          <p class="flex items-center gap-2 rounded-xl border border-primary/30 bg-primary/10 p-3 text-xs">
            <TriangleAlert class="size-4 shrink-0 text-primary" />
            {todoCards.length} ticket{todoCards.length === 1 ? '' : 's'} waiting for the scheduler to pick up.
          </p>
        {/if}
        {#if inProgress.length > 0}
          <p class="flex items-center gap-2 rounded-xl border border-primary/30 bg-primary/10 p-3 text-xs">
            <Sparkles class="size-4 shrink-0 text-primary" />
            {inProgress.length} in progress: {inProgress
              .map((c) => `${cardLabel(c)} (${c.state || 'queued'})`)
              .join(', ')}
          </p>
        {/if}

        <div class="grid gap-4 md:grid-cols-2 xl:grid-cols-4">
          {#each data.board.columns as col (col.id)}
            <div
              class="flex min-h-[10rem] flex-col gap-3 rounded-xl border border-border bg-card p-4"
              role="list"
              ondragover={(e) => {
                if (col.id === 'todo') e.preventDefault()
              }}
              ondrop={() => drop(col.id)}
            >
              <div class="flex items-center justify-between">
                <h3 class="text-sm font-semibold">{col.title}</h3>
                <Badge variant="secondary">{col.cards.length}</Badge>
              </div>
              {#each col.cards as card (card.id)}
                <div
                  class="rounded-lg border border-border bg-muted/40 p-3"
                  draggable={col.id === 'evaluate'}
                  ondragstart={() => (dragging = card.id)}
                  ondragend={() => (dragging = '')}
                  role="listitem"
                >
                  <div class="flex items-center justify-between gap-2">
                    <span class="font-medium">{cardLabel(card)}</span>
                    <button
                      class="text-xs text-muted-foreground hover:text-danger"
                      onclick={() => removeCard(card.id)}
                      disabled={busy === 'remove:' + card.id}
                      title="Remove from board"
                      aria-label="Remove from board"
                    >
                      ✕
                    </button>
                  </div>
                  <div class="mt-1 flex flex-wrap gap-1">
                    <Badge variant="outline" class="capitalize">{cardArea(card)}</Badge>
                    {#if card.custom}<Badge variant="secondary">ticket</Badge>{/if}
                    {#if cardTier(card) !== null}<Badge variant="secondary">tier {cardTier(card)}</Badge>{/if}
                  </div>
                  {#if card.note}<p class="mt-2 text-xs text-muted-foreground">{card.note}</p>{/if}

                  {#if col.id === 'evaluate'}
                    <Button
                      size="sm"
                      class="mt-2 w-full"
                      onclick={() => moveToTodo(card.id)}
                      disabled={busy === 'move:' + card.id}
                    >
                      {busy === 'move:' + card.id ? 'Moving…' : 'Move to Todo →'}
                    </Button>
                  {:else if col.id === 'todo'}
                    <p class="mt-2 text-xs text-muted-foreground">Waiting for the scheduler to pick it up.</p>
                  {:else if col.id === 'doing'}
                    <div class="mt-2 flex flex-wrap items-center gap-1">
                      {#if card.agent}<Badge variant="secondary">🤖 {card.agent}</Badge>{/if}
                      <Badge variant="outline">{card.state || 'queued'}</Badge>
                    </div>
                    {#if card.outDir}
                      <p class="mt-1 break-all text-[11px] text-muted-foreground">
                        new folder: <code class="rounded bg-muted px-1">{card.outDir}</code>
                      </p>
                    {/if}
                  {:else if col.id === 'done'}
                    <Button variant="outline" size="sm" class="mt-2 w-full" onclick={() => startReopen(card.id)}>
                      Reopen…
                    </Button>
                  {/if}

                  {#if card.comments && card.comments.length > 0}
                    <ul class="mt-2 space-y-1">
                      {#each card.comments as c, i (i)}
                        <li class="rounded-lg bg-muted p-2 text-[11px] text-muted-foreground">
                          <span class="text-warn">reopen:</span>
                          {c.text}
                          {#if c.images && c.images.length > 0}
                            <span> · {c.images.length} image{c.images.length === 1 ? '' : 's'}</span>
                          {/if}
                        </li>
                      {/each}
                    </ul>
                  {/if}
                </div>
              {/each}
              {#if col.cards.length === 0}
                <p class="rounded-lg border border-dashed border-border p-3 text-center text-xs text-muted-foreground">
                  {col.id === 'evaluate' ? 'Plan a rewrite or create a ticket' : 'Nothing here'}
                </p>
              {/if}
            </div>
          {/each}
        </div>
      </Tabs.Content>

      <!-- Plan of record -->
      <Tabs.Content value="plan" class="mt-4 space-y-4">
        {#if data.plan.length === 0}
          <Card.Root>
            <Card.Content class="p-6 text-sm text-muted-foreground">
              Nothing on the board yet. Plan a rewrite or create a ticket from the board tab.
            </Card.Content>
          </Card.Root>
        {:else}
          <ul class="space-y-3">
            {#each data.plan as p (p.id)}
              <li class="rounded-xl border border-border bg-card p-4">
                <div class="flex flex-wrap items-center gap-2">
                  <Badge variant="success">{p.column}</Badge>
                  <strong>{p.title}</strong>
                  <span class="text-xs text-muted-foreground capitalize">
                    {p.area || p.target.area}{p.custom ? ' · ticket' : ''}
                  </span>
                </div>
                {#if p.note}<p class="mt-1 text-xs text-muted-foreground">{p.note}</p>{/if}
                {#if p.agent || p.state}
                  <p class="mt-1 flex flex-wrap items-center gap-1 text-xs text-muted-foreground">
                    {#if p.agent}<Badge variant="secondary">🤖 {p.agent}</Badge>{/if}
                    {#if p.state}<Badge variant="outline">{p.state}</Badge>{/if}
                    {#if p.outDir}<span>recreates into <code class="rounded bg-muted px-1">{p.outDir}</code></span>{/if}
                  </p>
                {/if}
                <div class="mt-2 flex flex-wrap gap-1">
                  {#each p.steps as step (step)}<Badge variant="outline">{step}</Badge>{/each}
                </div>
              </li>
            {/each}
          </ul>
          <p class="text-xs text-muted-foreground">
            Stored in the project at <code class="rounded bg-muted px-1">.ai-context/rewrite/</code> — the same file the
            CLI reads. Picking a ticket up scaffolds the recreated project under
            <code class="rounded bg-muted px-1">.ai-context/rewrite/out/</code>; the source is never edited and nothing
            is executed.
          </p>
        {/if}
      </Tabs.Content>
    </Tabs.Root>
  {/if}
</div>

<!-- Reopen modal: a Done ticket moved back to In Progress needs a reason. -->
<Dialog.Root bind:open={reopenOpen}>
  <Dialog.Content class="sm:max-w-lg">
    <Dialog.Title>Reopen {reopenLabel}</Dialog.Title>
    <Dialog.Description>
      Say what went wrong. The scheduler picks the ticket up and re-runs the pipeline.
    </Dialog.Description>
    
    <div class="space-y-4 py-2">
      <label class="block space-y-1.5">
        <span class="text-xs font-semibold uppercase tracking-wide text-slate-400">Problem description <span class="text-danger">*</span></span>
        <textarea
          class="field"
          rows="4"
          placeholder="e.g. The new header overflows on mobile screens..."
          bind:value={reopenComment}
        ></textarea>
      </label>
      
      <label class="block space-y-1.5">
        <span class="text-xs font-semibold uppercase tracking-wide text-slate-400">Attach screenshots</span>
        <div class="rounded-xl border border-dashed border-border bg-[var(--surface-2)] p-4 text-center transition hover:border-brand-500/50">
          <input
            type="file"
            accept="image/*"
            multiple
            class="block w-full cursor-pointer text-sm text-slate-500 file:mr-4 file:cursor-pointer file:rounded-md file:border-0 file:bg-brand-500/10 file:px-4 file:py-2 file:text-sm file:font-semibold file:text-brand-500 hover:file:bg-brand-500/20"
            onchange={onReopenFiles}
          />
        </div>
      </label>
    </div>

    {#if reopenImages.length > 0}
      <div class="flex flex-wrap gap-2">
        {#each reopenImages as img}
          <div class="relative h-16 w-16 overflow-hidden rounded-lg border border-border shadow-sm">
            <img src={img.data} alt={img.name} class="h-full w-full object-cover" />
          </div>
        {/each}
      </div>
    {/if}

    <footer class="mt-2 flex justify-end gap-2">
      <Dialog.Close>
        {#snippet child({ props })}<Button {...props} variant="outline" disabled={reopenBusy}>Cancel</Button>{/snippet}
      </Dialog.Close>
      <Button onclick={submitReopen} disabled={reopenBusy || !reopenComment.trim()}>
        {reopenBusy ? 'Reopening…' : 'Reopen'}
      </Button>
    </footer>
  </Dialog.Content>
</Dialog.Root>
