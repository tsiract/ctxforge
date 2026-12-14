<script lang="ts">
  import { api } from '../lib/api'
  import { app } from '../lib/app.svelte'
  import { router } from '../lib/router.svelte'
  import type { EventFilters, EventsResponse } from '../lib/types'
  import { SvelteURLSearchParams } from 'svelte/reactivity'
  import FilterChips from '../lib/components/FilterChips.svelte'
  import InfoTooltip from '../components/InfoTooltip.svelte'

  let data = $state<EventsResponse>({ events: [], total: 0, queued: 0, kinds: [] })
  let loading = $state(true)
  let busy = $state(false)

  // Filters live in the URL (?kind=, ?status=) so a filtered view is linkable
  // and survives a reload — browser back/forward just re-reads the query.
  let filters = $derived.by((): EventFilters => {
    const p = new SvelteURLSearchParams(router.search)
    return { kind: p.get('kind') ?? '', status: p.get('status') ?? '' }
  })

  const statusOptions: { value: string; label: string }[] = [
    { value: '', label: 'All' },
    { value: 'queued', label: 'Queued' },
    { value: 'running', label: 'Running' },
    { value: 'done', label: 'Done' },
    { value: 'error', label: 'Error' }
  ]

  // The kind filter's options come from the data; prepend the "All" reset.
  let kindOptions = $derived([{ value: '', label: 'All' }, ...data.kinds.map((k) => ({ value: k, label: k }))])

  const statusChip: Record<string, string> = {
    queued: 'chip chip-warn',
    running: 'chip chip-warn',
    done: 'chip chip-success',
    error: 'chip !border-rose-400/40 !bg-rose-400/10 !text-rose-500'
  }

  async function load() {
    loading = true
    try {
      data = await api.events(filters)
    } catch (e) {
      app.toast((e as Error).message, 'error')
    } finally {
      loading = false
    }
  }

  // Re-run whenever the URL filters change (including back/forward navigation):
  // load() reads `filters` synchronously, so the effect re-subscribes on change.
  $effect(() => {
    void load()
  })

  let queued = $derived(data.events.filter((e) => e.status === 'queued'))
  let history = $derived(data.events.filter((e) => e.status !== 'queued'))

  async function runNow(id: string) {
    busy = true
    try {
      await api.sendEvent(id)
      app.toast('Process ran', 'success')
      await load()
    } catch (e) {
      app.toast((e as Error).message, 'error')
    } finally {
      busy = false
    }
  }

  async function remove(id: string) {
    try {
      await api.deleteEvent(id)
      await load()
    } catch (e) {
      app.toast((e as Error).message, 'error')
    }
  }

  async function clearAll() {
    busy = true
    try {
      await api.clearEvents()
      app.toast('Audit log cleared', 'success')
      await load()
    } catch (e) {
      app.toast((e as Error).message, 'error')
    } finally {
      busy = false
    }
  }

  function stamp(iso: string) {
    if (!iso) return ''
    const d = new Date(iso)
    return Number.isNaN(d.getTime()) ? iso : d.toLocaleString()
  }
</script>

<div class="space-y-6">
  <header class="flex flex-wrap items-end justify-between gap-3">
    <div class="flex items-center gap-2">
      <h1 class="text-2xl font-semibold">Audit log</h1>
      <InfoTooltip
        text="Every process the tooling UI runs is recorded here. Deferred work waits in the queue until its timer elapses or you run it now."
      />
    </div>
    <div class="flex flex-wrap items-center gap-2">
      <span class="chip">{data.total} events</span>
      <span class="chip chip-warn">{data.queued} queued</span>
      <button class="btn btn-danger text-xs" onclick={clearAll} disabled={busy || data.total === 0}>Clear log</button>
    </div>
  </header>

  <!-- Filters: state is in the URL, not hidden in globals. -->
  <section class="card space-y-3 p-4">
    <FilterChips param="kind" base="/audit" label="Kind" options={kindOptions} />
    <FilterChips param="status" base="/audit" label="Status" options={statusOptions} />
    <p class="text-xs text-slate-400">
      Linkable view: <code class="rounded bg-slate-700/40 px-1">
        /audit{filters.kind || filters.status
          ? `?${new URLSearchParams(Object.entries(filters).filter(([, v]) => v)).toString()}`
          : ''}
      </code>
    </p>
  </section>

  <!-- Queue -->
  {#if queued.length}
    <section class="card p-5">
      <h2 class="mb-3 font-semibold">Queue · waiting</h2>
      <ul class="divide-y divide-slate-700/40">
        {#each queued as e (e.id)}
          <li class="flex flex-wrap items-center justify-between gap-3 py-3">
            <div class="min-w-0">
              <div class="flex flex-wrap items-center gap-2">
                <span class="font-medium">{e.action || e.kind}</span>
                <span class="chip">{e.kind}</span>
                {#if e.due_at}<span class="text-xs text-slate-400">due {stamp(e.due_at)}</span>{/if}
              </div>
              {#if e.subject}<p class="mt-0.5 truncate text-xs text-slate-400">{e.subject}</p>{/if}
            </div>
            <div class="flex gap-2">
              <button class="btn btn-primary text-xs" onclick={() => runNow(e.id)} disabled={busy}>Run now</button>
              <button class="btn btn-danger text-xs" onclick={() => remove(e.id)}>Delete</button>
            </div>
          </li>
        {/each}
      </ul>
    </section>
  {/if}

  <!-- History -->
  <section class="card p-5">
    <h2 class="mb-3 font-semibold">History</h2>
    {#if loading}
      <p class="text-sm text-slate-400">Loading…</p>
    {:else if history.length === 0}
      <p class="text-sm text-slate-400">No recorded processes match this filter.</p>
    {:else}
      <div class="overflow-x-auto">
        <table class="w-full text-left text-sm">
          <thead class="text-xs uppercase tracking-wide text-slate-400">
            <tr>
              <th class="py-2 pr-3">When</th>
              <th class="py-2 pr-3">Kind</th>
              <th class="py-2 pr-3">Action</th>
              <th class="py-2 pr-3">Status</th>
              <th class="py-2 pr-3">Subject</th>
              <th class="py-2 pr-3">Detail</th>
              <th class="py-2"></th>
            </tr>
          </thead>
          <tbody class="divide-y divide-slate-700/40">
            {#each history as e (e.id)}
              <tr>
                <td class="whitespace-nowrap py-2 pr-3 text-xs text-slate-400">{stamp(e.created_at)}</td>
                <td class="py-2 pr-3"><span class="chip">{e.kind}</span></td>
                <td class="py-2 pr-3">{e.action}</td>
                <td class="py-2 pr-3"><span class={statusChip[e.status] ?? 'chip'}>{e.status}</span></td>
                <td class="max-w-[220px] truncate py-2 pr-3 text-slate-300">{e.subject}</td>
                <td class="max-w-[280px] truncate py-2 pr-3 text-xs text-slate-400" title={e.result || e.detail}>
                  {e.detail}{e.result ? ` — ${e.result}` : ''}
                </td>
                <td class="py-2"><button class="btn btn-ghost text-xs" onclick={() => remove(e.id)}>Delete</button></td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    {/if}
  </section>
</div>
