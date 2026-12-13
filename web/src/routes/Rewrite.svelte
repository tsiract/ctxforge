<script lang="ts">
  import { api } from '../lib/api'
  import { app } from '../lib/app.svelte'
  import { router, navigate } from '../lib/router.svelte'
  import type { RewriteCard, RewriteImage, RewriteView } from '../lib/types'

  // Re-write to: ctxforge offers a migration to an optimized stack, never a
  // downgrade. The board columns are Evaluate > Todo > In Progress > Done. The
  // user only moves a ticket Evaluate -> Todo; the scheduler picks it up and
  // drives analysis, implement, verification and (for a front-end ticket) e2e to
  // Done. A Done ticket is reopened with a reason, and may attach images.
  // ctxforge rewrites no code and never edits the source project.
  let data = $state<RewriteView>({
    suggestion: { source: [], offers: [], blocked: [] },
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

  // New ticket form.
  let ticketTitle = $state('')
  let ticketArea = $state('')
  let ticketNote = $state('')

  // Reopen dialog: a Done ticket moved back to In Progress needs a reason.
  let reopenFor = $state('')
  let reopenComment = $state('')
  let reopenImages = $state<RewriteImage[]>([])
  let reopenBusy = $state(false)

  // Both the reveal and the area filter live in the URL so the view is
  // linkable and survives a reload — browser back/forward re-reads the query.
  let open = $derived(new URLSearchParams(router.search).get('open') === '1')
  let areaFilter = $derived(new URLSearchParams(router.search).get('area') ?? '')

  let offers = $derived(
    areaFilter ? data.suggestion.offers.filter((o) => o.target.area === areaFilter) : data.suggestion.offers
  )
  let areas = $derived([...new Set(data.suggestion.offers.map((o) => o.target.area))])
  let onBoard = $derived(new Set(data.board.columns.flatMap((c) => c.cards.map((card) => card.target ?? card.id))))
  let todoCards = $derived(data.board.columns.find((c) => c.id === 'todo')?.cards ?? [])
  let inProgress = $derived(data.board.columns.find((c) => c.id === 'doing')?.cards ?? [])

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

  function reveal() {
    navigate('/rewrite?open=1')
  }

  function setArea(a: string) {
    navigate('/rewrite?open=1' + (a ? `&area=${a}` : ''))
  }

  async function addCard(target: string) {
    busy = 'add:' + target
    try {
      const res = await api.addRewriteCard({ target })
      data = { ...data, board: res.board, plan: res.plan, ticketWarning: hasOpenCurated(res.board) }
      app.toast(`${targetInfo(target).label} added to Evaluate`, 'success')
    } catch (e) {
      app.toast((e as Error).message, 'error')
    } finally {
      busy = ''
    }
  }

  // Recompute the warning from the returned board so it hides the moment the
  // last curated ticket reaches Done.
  function hasOpenCurated(board: RewriteView['board']): boolean {
    return board.columns.some((col) => col.id !== 'done' && col.cards.some((card) => !card.custom))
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
      reopenFor = ''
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
  <header class="flex flex-wrap items-end justify-between gap-3">
    <div>
      <h1 class="text-2xl font-semibold">Re-write to</h1>
      <p class="text-sm text-slate-400">
        Migrate to a more optimized language or tool. Context Forge only offers upgrades over the stack you already use
        — never a downgrade. Move a ticket from <strong>Evaluate</strong> to <strong>Todo</strong> and the scheduler
        picks it up: analysis, implement, verification and — for a front-end ticket — e2e to <strong>Done</strong>. It
        recreates the project into a new folder and never edits the original. It plans; it rewrites no code.
      </p>
    </div>
    <button class="btn btn-ghost text-xs" onclick={load} disabled={loading}>Refresh</button>
  </header>

  {#if loading}
    <div class="card p-6 text-slate-400">Loading…</div>
  {:else if !open}
    <!-- The board only shows once the user clicks "Re-write to". -->
    <section class="card space-y-4 p-6">
      <p class="text-sm text-slate-400">
        Ask Context Forge to look at your project and propose rewriting it into a more optimized stack. It reads the
        facts it already extracted and offers only genuine upgrades.
      </p>
      <div class="flex flex-wrap items-center gap-3">
        <button class="btn btn-primary" onclick={reveal}>Re-write to…</button>
        <span class="text-xs text-slate-500">
          {data.suggestion.offers.length} upgrade{data.suggestion.offers.length === 1 ? '' : 's'} available for the detected
          stack
        </span>
      </div>
    </section>
  {:else}
    <!-- Detected stack -->
    <section class="card space-y-3 p-5">
      <h2 class="text-sm font-semibold uppercase tracking-wide text-slate-400">Your detected stack</h2>
      {#if data.suggestion.source.length === 0}
        <p class="text-sm text-slate-400">
          No stack was recognized in this project, so every curated target is offered as an addition.
        </p>
      {:else}
        <div class="flex flex-wrap gap-2">
          {#each data.suggestion.source as s (s.area)}
            <span class="chip">{s.area}: <strong>{s.stack}</strong> · tier {s.tier}</span>
          {/each}
        </div>
      {/if}
    </section>

    <!-- Area filter: state is in the URL, not hidden in globals. -->
    <section class="card flex flex-wrap items-center gap-2 p-4">
      <span class="text-xs font-semibold uppercase tracking-wide text-slate-400">Area</span>
      <button
        class="chip transition {areaFilter === '' ? 'border-brand-500 bg-brand-500/20' : 'hover:border-brand-500/50'}"
        onclick={() => setArea('')}
      >
        All
      </button>
      {#each areas as a (a)}
        <button
          class="chip transition {areaFilter === a ? 'border-brand-500 bg-brand-500/20' : 'hover:border-brand-500/50'}"
          onclick={() => setArea(a)}
        >
          {a}
        </button>
      {/each}
    </section>

    <!-- Recommended targets -->
    <section class="space-y-3">
      <h2 class="text-sm font-semibold uppercase tracking-wide text-slate-400">Recommended upgrades</h2>
      {#if offers.length === 0}
        <p class="text-sm text-slate-400">
          No upgrade to offer in this area — you are already on the most optimized stack for it.
        </p>
      {:else}
        <div class="grid gap-4 md:grid-cols-2 xl:grid-cols-3">
          {#each offers as o (o.target.id)}
            <article class="card flex flex-col gap-3 p-5">
              <div class="flex items-center gap-3">
                <span class="grid h-10 w-10 place-items-center rounded-xl bg-brand-500/20 text-lg">⇄</span>
                <div class="min-w-0">
                  <h3 class="font-semibold">{o.target.label}</h3>
                  <p class="truncate text-xs text-slate-400">
                    {o.target.area} · {o.target.language} · {o.target.toolchain}
                  </p>
                </div>
              </div>
              <div class="flex flex-wrap gap-2">
                <span class={o.upgrade ? 'chip chip-success' : 'chip'}>
                  {o.upgrade ? 'upgrade' : 'adds a new area'}
                </span>
                <span class="chip">tier {o.target.level}</span>
              </div>
              <p class="text-xs text-slate-400">{o.reason}</p>
              <details class="text-xs text-slate-400">
                <summary class="cursor-pointer">Why it is more optimized</summary>
                <ul class="mt-2 list-disc space-y-1 pl-4">
                  {#each o.target.strengths as str (str)}<li>{str}</li>{/each}
                </ul>
                <ul class="mt-2 list-disc space-y-1 pl-4">
                  {#each o.target.tradeoffs as tr (tr)}<li>tradeoff: {tr}</li>{/each}
                </ul>
              </details>
              <div class="mt-auto flex items-center gap-2">
                {#if onBoard.has(o.target.id)}
                  <span class="chip chip-success">on the board</span>
                {:else}
                  <button
                    class="btn btn-primary text-xs"
                    onclick={() => addCard(o.target.id)}
                    disabled={busy === 'add:' + o.target.id}
                  >
                    {busy === 'add:' + o.target.id ? 'Adding…' : 'Plan this rewrite'}
                  </button>
                {/if}
                <a class="text-xs text-brand-500 underline" href={o.target.docs} target="_blank" rel="noreferrer">
                  docs
                </a>
              </div>
            </article>
          {/each}
        </div>
      {/if}
    </section>

    <!-- Not offered: reported, never hidden, so the user sees ctxforge refuses a downgrade. -->
    {#if data.suggestion.blocked.length > 0}
      <section class="card space-y-2 p-5">
        <h2 class="text-sm font-semibold uppercase tracking-wide text-slate-400">
          Not offered (already met or beaten)
        </h2>
        <p class="text-xs text-slate-500">These are shown so it is clear Context Forge will not propose a downgrade.</p>
        <ul class="space-y-1 text-xs text-slate-400">
          {#each data.suggestion.blocked as b (b.target.id)}
            <li><strong class="text-slate-300">{b.target.label}</strong> — {b.reason}</li>
          {/each}
        </ul>
      </section>
    {/if}

    <!-- Create a ticket. Warn that it can alter the original rewrite plan,
         unless every planned (curated) ticket is already Done. -->
    <section class="card space-y-3 p-5">
      <h2 class="text-sm font-semibold uppercase tracking-wide text-slate-400">Create a ticket</h2>
      {#if data.ticketWarning}
        <p class="rounded-xl border border-amber-500/40 bg-amber-500/10 p-3 text-xs text-amber-200">
          ⚠ A ticket you add names work of its own; it can alter the original rewriting plan.
        </p>
      {:else}
        <p class="text-xs text-slate-500">
          Every planned ticket is Done, so a new ticket will not change the rewriting plan.
        </p>
      {/if}
      <div class="grid gap-2 md:grid-cols-[1fr_10rem]">
        <input class="field" placeholder="Ticket title" bind:value={ticketTitle} aria-label="Ticket title" />
        <select class="field" bind:value={ticketArea} aria-label="Ticket area">
          <option value="">area (optional)</option>
          <option value="backend">backend</option>
          <option value="data">data</option>
          <option value="frontend">frontend</option>
          <option value="mobile">mobile</option>
          <option value="edge">edge</option>
          <option value="desktop">desktop</option>
        </select>
      </div>
      <textarea class="field" rows="2" placeholder="Detail (optional)" bind:value={ticketNote}></textarea>
      <div class="flex items-center gap-2">
        <button
          class="btn btn-primary text-xs"
          onclick={createTicket}
          disabled={busy === 'ticket' || !ticketTitle.trim()}
        >
          {busy === 'ticket' ? 'Creating…' : 'Create ticket'}
        </button>
        <span class="text-xs text-slate-500">A front-end ticket gets an e2e stage with screenshots.</span>
      </div>
    </section>

    <!-- Kanban board -->
    <section class="space-y-3">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <h2 class="text-sm font-semibold uppercase tracking-wide text-slate-400">Ticket board</h2>
        <span class="text-xs text-slate-500"> Move a ticket Evaluate → Todo; the scheduler drives it to Done. </span>
      </div>
      {#if todoCards.length > 0}
        <p class="rounded-xl border border-brand-500/30 bg-brand-500/10 p-3 text-xs text-slate-300">
          ⏳ {todoCards.length} ticket{todoCards.length === 1 ? '' : 's'} waiting for the scheduler to pick up.
        </p>
      {/if}
      {#if inProgress.length > 0}
        <p class="rounded-xl border border-brand-500/30 bg-brand-500/10 p-3 text-xs text-slate-300">
          🤖 {inProgress.length} ticket{inProgress.length === 1 ? '' : 's'} in progress: {inProgress
            .map((c) => `${cardLabel(c)} (${c.state || 'queued'})`)
            .join(', ')}
        </p>
      {/if}
      <div class="grid gap-4 md:grid-cols-2 xl:grid-cols-4">
        {#each data.board.columns as col (col.id)}
          <div
            class="card flex min-h-[10rem] flex-col gap-3 p-4"
            role="list"
            ondragover={(e) => {
              if (col.id === 'todo') e.preventDefault()
            }}
            ondrop={() => drop(col.id)}
          >
            <div class="flex items-center justify-between">
              <h3 class="text-sm font-semibold">{col.title}</h3>
              <span class="chip">{col.cards.length}</span>
            </div>
            {#each col.cards as card (card.id)}
              <div
                class="rounded-xl border border-slate-700/40 bg-slate-900/40 p-3"
                draggable={col.id === 'evaluate'}
                ondragstart={() => (dragging = card.id)}
                ondragend={() => (dragging = '')}
                role="listitem"
              >
                <div class="flex items-center justify-between gap-2">
                  <span class="font-medium">{cardLabel(card)}</span>
                  <button
                    class="text-xs text-slate-500 hover:text-rose-400"
                    onclick={() => removeCard(card.id)}
                    disabled={busy === 'remove:' + card.id}
                    title="Remove from board"
                  >
                    ✕
                  </button>
                </div>
                <div class="mt-1 flex flex-wrap gap-1">
                  <span class="chip">{cardArea(card)}</span>
                  {#if card.custom}<span class="chip">ticket</span>{/if}
                  {#if cardTier(card) !== null}<span class="chip">tier {cardTier(card)}</span>{/if}
                </div>
                {#if card.note}<p class="mt-2 text-xs text-slate-400">{card.note}</p>{/if}

                {#if col.id === 'evaluate'}
                  <button
                    class="btn btn-primary mt-2 w-full text-xs"
                    onclick={() => moveToTodo(card.id)}
                    disabled={busy === 'move:' + card.id}
                  >
                    {busy === 'move:' + card.id ? 'Moving…' : 'Move to Todo →'}
                  </button>
                {:else if col.id === 'todo'}
                  <p class="mt-2 text-xs text-slate-500">Waiting for the scheduler to pick it up.</p>
                {:else if col.id === 'doing'}
                  <div class="mt-2 flex flex-wrap items-center gap-1">
                    {#if card.agent}<span class="chip">🤖 {card.agent}</span>{/if}
                    <span class="chip">{card.state || 'queued'}</span>
                  </div>
                  {#if card.outDir}
                    <p class="mt-1 break-all text-[11px] text-slate-500">
                      new folder: <code class="rounded bg-slate-700/40 px-1">{card.outDir}</code>
                    </p>
                  {/if}
                {:else if col.id === 'done'}
                  <button class="btn btn-ghost mt-2 w-full text-xs" onclick={() => startReopen(card.id)}>
                    Reopen…
                  </button>
                {/if}

                {#if card.comments && card.comments.length > 0}
                  <ul class="mt-2 space-y-1">
                    {#each card.comments as c, i (i)}
                      <li class="rounded-lg bg-slate-800/50 p-2 text-[11px] text-slate-400">
                        <span class="text-amber-200">reopen:</span>
                        {c.text}
                        {#if c.images && c.images.length > 0}
                          <span class="text-slate-500">
                            · {c.images.length} image{c.images.length === 1 ? '' : 's'}
                          </span>
                        {/if}
                      </li>
                    {/each}
                  </ul>
                {/if}
              </div>
            {/each}
            {#if col.cards.length === 0}
              <p class="rounded-xl border border-dashed border-slate-700/40 p-3 text-center text-xs text-slate-500">
                {col.id === 'evaluate' ? 'Plan a rewrite or create a ticket' : 'Nothing here'}
              </p>
            {/if}
          </div>
        {/each}
      </div>
    </section>

    <!-- Plan of record -->
    {#if data.plan.length > 0}
      <section class="card space-y-3 p-5">
        <h2 class="text-sm font-semibold uppercase tracking-wide text-slate-400">Migration plan</h2>
        <ul class="space-y-3">
          {#each data.plan as p (p.id)}
            <li class="rounded-xl border border-slate-700/40 bg-slate-900/30 p-4">
              <div class="flex flex-wrap items-center gap-2">
                <span class="chip chip-success">{p.column}</span>
                <strong>{p.title}</strong>
                <span class="text-xs text-slate-400">{p.area || p.target.area}{p.custom ? ' · ticket' : ''}</span>
              </div>
              {#if p.note}<p class="mt-1 text-xs text-slate-400">{p.note}</p>{/if}
              {#if p.agent || p.state}
                <p class="mt-1 flex flex-wrap items-center gap-1 text-xs text-slate-400">
                  {#if p.agent}<span class="chip">🤖 {p.agent}</span>{/if}
                  {#if p.state}<span class="chip">{p.state}</span>{/if}
                  {#if p.outDir}<span>
                      recreates into <code class="rounded bg-slate-700/40 px-1">{p.outDir}</code>
                    </span>{/if}
                </p>
              {/if}
              <div class="mt-2 flex flex-wrap gap-1">
                {#each p.steps as step (step)}<span class="chip">{step}</span>{/each}
              </div>
            </li>
          {/each}
        </ul>
        <p class="text-xs text-slate-500">
          The board is stored in the project at <code class="rounded bg-slate-700/40 px-1">.ai-context/rewrite/</code> —
          the same file the CLI reads. Picking a ticket up scaffolds the recreated project into a new folder under
          <code class="rounded bg-slate-700/40 px-1">.ai-context/rewrite/out/</code>; the source project is never
          edited, and nothing is executed.
        </p>
      </section>
    {/if}
  {/if}

  <!-- Reopen dialog: a Done ticket moved back to In Progress needs a reason. -->
  {#if reopenFor}
    <div
      class="fixed inset-0 z-50 grid place-items-center bg-slate-950/70 p-4"
      role="dialog"
      aria-modal="true"
      aria-label="Reopen ticket"
    >
      <div class="card w-full max-w-lg space-y-3 p-5">
        <h2 class="text-lg font-semibold">Reopen {reopenFor}</h2>
        <p class="text-xs text-slate-400">
          Say what went wrong. The scheduler picks the ticket up again and re-runs the pipeline.
        </p>
        <textarea
          class="field"
          rows="4"
          placeholder="What is the problem?"
          aria-label="Reopen comment"
          bind:value={reopenComment}></textarea>
        <input
          class="field"
          type="file"
          accept="image/*"
          multiple
          aria-label="Attach images"
          onchange={onReopenFiles}
        />
        {#if reopenImages.length > 0}
          <p class="text-xs text-slate-400">
            {reopenImages.length} image{reopenImages.length === 1 ? '' : 's'} attached
          </p>
        {/if}
        <div class="flex justify-end gap-2">
          <button class="btn btn-ghost text-xs" onclick={() => (reopenFor = '')} disabled={reopenBusy}>Cancel</button>
          <button class="btn btn-primary text-xs" onclick={submitReopen} disabled={reopenBusy || !reopenComment.trim()}>
            {reopenBusy ? 'Reopening…' : 'Reopen'}
          </button>
        </div>
      </div>
    </div>
  {/if}
</div>
