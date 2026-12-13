<script>
  import { api } from '../lib/api.js'
  import { app } from '../lib/app.svelte.js'
  import { router, navigate } from '../lib/router.svelte.js'

  // Re-write to: ctxforge offers a migration to an optimized stack, never a
  // downgrade. The Kanban board only appears once the user clicks "Re-write to".
  // The board is a plan of record: ctxforge rewrites no code and runs nothing.
  let data = $state({ suggestion: { source: [], offers: [], blocked: [] }, catalog: [], board: { columns: [] }, plan: [] })
  let loading = $state(true)
  let busy = $state('')
  let dragging = $state('')

  // Both the reveal and the area filter live in the URL so the view is
  // linkable and survives a reload — browser back/forward re-reads the query.
  let open = $derived(new URLSearchParams(router.search).get('open') === '1')
  let areaFilter = $derived(new URLSearchParams(router.search).get('area') ?? '')

  let offers = $derived(areaFilter ? data.suggestion.offers.filter((o) => o.target.area === areaFilter) : data.suggestion.offers)
  let areas = $derived([...new Set(data.suggestion.offers.map((o) => o.target.area))])
  let onBoard = $derived(new Set(data.board.columns.flatMap((c) => c.cards.map((card) => card.target))))

  function targetInfo(id) {
    return data.catalog.find((t) => t.id === id) ?? { id, label: id, area: '', level: 0 }
  }

  async function load() {
    loading = true
    try {
      data = await api.rewrite()
    } catch (e) {
      app.toast(e.message, 'error')
    } finally {
      loading = false
    }
  }
  load()

  function reveal() {
    navigate('/rewrite?open=1')
  }

  function setArea(a) {
    navigate('/rewrite?open=1' + (a ? `&area=${a}` : ''))
  }

  async function addCard(target) {
    busy = 'add:' + target
    try {
      const res = await api.addRewriteCard({ target, column: 'proposed' })
      data = { ...data, board: res.board, plan: res.plan }
      app.toast(`${targetInfo(target).label} added to Proposed`, 'success')
    } catch (e) {
      app.toast(e.message, 'error')
    } finally {
      busy = ''
    }
  }

  async function moveCard(target, column) {
    busy = 'move:' + target
    try {
      const res = await api.moveRewriteCard(target, column)
      data = { ...data, board: res.board, plan: res.plan }
    } catch (e) {
      app.toast(e.message, 'error')
    } finally {
      busy = ''
    }
  }

  async function removeCard(target) {
    busy = 'remove:' + target
    try {
      const res = await api.removeRewriteCard(target)
      data = { ...data, board: res.board, plan: res.plan }
      app.toast('Removed from the board', 'success')
    } catch (e) {
      app.toast(e.message, 'error')
    } finally {
      busy = ''
    }
  }

  function drop(column) {
    const target = dragging
    dragging = ''
    if (target) moveCard(target, column)
  }
</script>

<div class="space-y-6">
  <header class="flex flex-wrap items-end justify-between gap-3">
    <div>
      <h1 class="text-2xl font-semibold">Re-write to</h1>
      <p class="text-sm text-slate-400">
        Migrate to a more optimized language or tool. Context Forge only offers upgrades over the stack you already use — never a downgrade. It plans; it rewrites no code.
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
        Ask Context Forge to look at your project and propose rewriting it into a more optimized stack. It reads the facts it already extracted and offers only genuine upgrades.
      </p>
      <div class="flex flex-wrap items-center gap-3">
        <button class="btn btn-primary" onclick={reveal}>Re-write to…</button>
        <span class="text-xs text-slate-500">
          {data.suggestion.offers.length} upgrade{data.suggestion.offers.length === 1 ? '' : 's'} available for the detected stack
        </span>
      </div>
    </section>
  {:else}
    <!-- Detected stack -->
    <section class="card space-y-3 p-5">
      <h2 class="text-sm font-semibold uppercase tracking-wide text-slate-400">Your detected stack</h2>
      {#if data.suggestion.source.length === 0}
        <p class="text-sm text-slate-400">No stack was recognized in this project, so every curated target is offered as an addition.</p>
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
      <button class="chip transition {areaFilter === '' ? 'border-brand-500 bg-brand-500/20' : 'hover:border-brand-500/50'}" onclick={() => setArea('')}>All</button>
      {#each areas as a (a)}
        <button class="chip transition {areaFilter === a ? 'border-brand-500 bg-brand-500/20' : 'hover:border-brand-500/50'}" onclick={() => setArea(a)}>{a}</button>
      {/each}
    </section>

    <!-- Recommended targets -->
    <section class="space-y-3">
      <h2 class="text-sm font-semibold uppercase tracking-wide text-slate-400">Recommended upgrades</h2>
      {#if offers.length === 0}
        <p class="text-sm text-slate-400">No upgrade to offer in this area — you are already on the most optimized stack for it.</p>
      {:else}
        <div class="grid gap-4 md:grid-cols-2 xl:grid-cols-3">
          {#each offers as o (o.target.id)}
            <article class="card flex flex-col gap-3 p-5">
              <div class="flex items-center gap-3">
                <span class="grid h-10 w-10 place-items-center rounded-xl bg-brand-500/20 text-lg">⇄</span>
                <div class="min-w-0">
                  <h3 class="font-semibold">{o.target.label}</h3>
                  <p class="truncate text-xs text-slate-400">{o.target.area} · {o.target.language} · {o.target.toolchain}</p>
                </div>
              </div>
              <div class="flex flex-wrap gap-2">
                <span class={o.upgrade ? 'chip chip-success' : 'chip'}>{o.upgrade ? 'upgrade' : 'adds a new area'}</span>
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
                  <button class="btn btn-primary text-xs" onclick={() => addCard(o.target.id)} disabled={busy === 'add:' + o.target.id}>
                    {busy === 'add:' + o.target.id ? 'Adding…' : 'Plan this rewrite'}
                  </button>
                {/if}
                <a class="text-xs text-brand-500 underline" href={o.target.docs} target="_blank" rel="noreferrer">docs</a>
              </div>
            </article>
          {/each}
        </div>
      {/if}
    </section>

    <!-- Not offered: reported, never hidden, so the user sees ctxforge refuses a downgrade. -->
    {#if data.suggestion.blocked.length > 0}
      <section class="card space-y-2 p-5">
        <h2 class="text-sm font-semibold uppercase tracking-wide text-slate-400">Not offered (already met or beaten)</h2>
        <p class="text-xs text-slate-500">These are shown so it is clear Context Forge will not propose a downgrade.</p>
        <ul class="space-y-1 text-xs text-slate-400">
          {#each data.suggestion.blocked as b (b.target.id)}
            <li><strong class="text-slate-300">{b.target.label}</strong> — {b.reason}</li>
          {/each}
        </ul>
      </section>
    {/if}

    <!-- Kanban board -->
    <section class="space-y-3">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <h2 class="text-sm font-semibold uppercase tracking-wide text-slate-400">Migration board</h2>
        <span class="text-xs text-slate-500">Drag a card between columns, or use its dropdown.</span>
      </div>
      <div class="grid gap-4 md:grid-cols-2 xl:grid-cols-4">
        {#each data.board.columns as col (col.id)}
          <div
            class="card flex min-h-[10rem] flex-col gap-3 p-4"
            role="list"
            ondragover={(e) => e.preventDefault()}
            ondrop={() => drop(col.id)}
          >
            <div class="flex items-center justify-between">
              <h3 class="text-sm font-semibold">{col.title}</h3>
              <span class="chip">{col.cards.length}</span>
            </div>
            {#each col.cards as card (card.target)}
              {@const t = targetInfo(card.target)}
              <div
                class="cursor-grab rounded-xl border border-slate-700/40 bg-slate-900/40 p-3"
                draggable="true"
                ondragstart={() => (dragging = card.target)}
                ondragend={() => (dragging = '')}
                role="listitem"
              >
                <div class="flex items-center justify-between gap-2">
                  <span class="font-medium">{t.label}</span>
                  <button class="text-xs text-slate-500 hover:text-rose-400" onclick={() => removeCard(card.target)} disabled={busy === 'remove:' + card.target} title="Remove from board">✕</button>
                </div>
                <div class="mt-1 flex flex-wrap gap-1">
                  <span class="chip">{t.area}</span>
                  <span class="chip">tier {t.level}</span>
                </div>
                {#if card.note}<p class="mt-2 text-xs text-slate-400">{card.note}</p>{/if}
                <select
                  class="field mt-2 py-1 text-xs"
                  value={col.id}
                  onchange={(e) => moveCard(card.target, e.currentTarget.value)}
                  disabled={busy === 'move:' + card.target}
                >
                  {#each data.board.columns as c (c.id)}
                    <option value={c.id}>{c.title}</option>
                  {/each}
                </select>
              </div>
            {/each}
            {#if col.cards.length === 0}
              <p class="rounded-xl border border-dashed border-slate-700/40 p-3 text-center text-xs text-slate-500">Drop a target here</p>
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
          {#each data.plan as p (p.target.id)}
            <li class="rounded-xl border border-slate-700/40 bg-slate-900/30 p-4">
              <div class="flex flex-wrap items-center gap-2">
                <span class="chip chip-success">{p.column}</span>
                <strong>{p.target.label}</strong>
                <span class="text-xs text-slate-400">{p.target.area} · {p.target.toolchain}</span>
              </div>
              {#if p.note}<p class="mt-1 text-xs text-slate-400">{p.note}</p>{/if}
              <div class="mt-2 flex flex-wrap gap-1">
                {#each p.steps as step (step)}<span class="chip">{step}</span>{/each}
              </div>
            </li>
          {/each}
        </ul>
        <p class="text-xs text-slate-500">
          The board is stored in the project at <code class="rounded bg-slate-700/40 px-1">.ai-context/rewrite/</code> — the same file the CLI reads. Nothing is rewritten or executed.
        </p>
      </section>
    {/if}
  {/if}
</div>
