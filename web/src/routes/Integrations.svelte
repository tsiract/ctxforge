<script lang="ts">
  import { api } from '../lib/api'
  import { app } from '../lib/app.svelte'
  import * as Dialog from '$lib/components/ui/dialog'
  import InfoTooltip from '../components/InfoTooltip.svelte'
  import Plus from '@lucide/svelte/icons/plus'
  import Plug from '@lucide/svelte/icons/plug'
  import Search from '@lucide/svelte/icons/search'
  import Trash2 from '@lucide/svelte/icons/trash-2'
  import ExternalLink from '@lucide/svelte/icons/external-link'
  import type { N8nInstance, N8nNode, N8nView } from '../lib/types'

  // Integrations are an add-driven catalog of n8n marketplace integrations.
  // ctxforge implements no connector of its own: n8n owns the connector, its
  // credentials and its triggers, and ctxforge records which node the user
  // wired up, the workflow id it lives in and the parameters they set. The
  // registry is a plain project file under .ai-context/integrations/n8n/.
  let view = $state<N8nView | null>(null)
  let loading = $state(true)
  let busy = $state(false)

  // Add/edit dialog state. A blank editingId adds a new instance; a set id
  // edits the existing one in place.
  let dialogOpen = $state(false)
  let editingId = $state('')
  let pickNodeID = $state('')
  let search = $state('')
  let workflowId = $state('')
  let baseUrl = $state('')
  let note = $state('')

  interface Row {
    id: number
    k: string
    v: string
  }
  let nextRowID = 0
  let rows = $state<Row[]>([])

  async function load() {
    loading = true
    try {
      view = await api.n8n()
    } catch (e) {
      app.toast((e as Error).message, 'error')
    } finally {
      loading = false
    }
  }
  void load()

  let nodes = $derived(new Map((view?.catalog ?? []).map((n) => [n.id, n])))
  let filtered = $derived.by(() => {
    const q = search.trim().toLowerCase()
    const list = view?.catalog ?? []
    if (!q) return list
    return list.filter((n) => n.name.toLowerCase().includes(q) || n.category.toLowerCase().includes(q))
  })

  function nodeName(id: string): string {
    return nodes.get(id)?.name ?? id
  }
  function nodeOf(id: string): N8nNode | undefined {
    return nodes.get(id)
  }

  function resetForm() {
    editingId = ''
    pickNodeID = ''
    search = ''
    workflowId = ''
    baseUrl = ''
    note = ''
    rows = []
  }

  function openAdd() {
    resetForm()
    dialogOpen = true
  }

  function openEdit(inst: N8nInstance) {
    editingId = inst.id
    pickNodeID = inst.node
    search = ''
    workflowId = inst.workflowId ?? ''
    baseUrl = inst.baseUrl ?? ''
    note = inst.note ?? ''
    rows = Object.entries(inst.params ?? {}).map(([k, v]) => ({ id: nextRowID++, k, v }))
    dialogOpen = true
  }

  function addRow() {
    rows = [...rows, { id: nextRowID++, k: '', v: '' }]
  }
  function removeRow(i: number) {
    rows = rows.filter((_, idx) => idx !== i)
  }

  async function submit() {
    if (!pickNodeID) return
    const params: Record<string, string> = {}
    for (const r of rows) {
      const k = r.k.trim()
      if (k) params[k] = r.v
    }
    const editing = !!editingId
    busy = true
    try {
      await api.addN8n({ id: editingId || undefined, node: pickNodeID, workflowId, baseUrl, params, note })
      dialogOpen = false
      resetForm()
      app.toast(editing ? 'Integration updated' : 'Integration added', 'success')
      await load()
    } catch (e) {
      app.toast((e as Error).message, 'error')
    } finally {
      busy = false
    }
  }

  async function remove(inst: N8nInstance) {
    busy = true
    try {
      await api.removeN8n(inst.id)
      app.toast('Integration removed', 'success')
      await load()
    } catch (e) {
      app.toast((e as Error).message, 'error')
    } finally {
      busy = false
    }
  }
</script>

<div class="space-y-6">
  <header class="flex flex-wrap items-start justify-between gap-3">
    <div class="flex items-center gap-2">
      <h1 class="text-2xl font-semibold">Integrations</h1>
      <InfoTooltip
        text="Integrations are n8n workflows. ctxforge implements no connector of its own — you build the workflow in n8n (which owns the credentials and triggers), then record the node, workflow id and parameters it uses here. ctxforge sends nothing anywhere."
      />
    </div>
    <button class="btn btn-primary" onclick={openAdd}>
      <Plus class="size-4" /> Add integration
    </button>
  </header>

  {#if loading}
    <div class="card p-6 text-slate-400">Loading…</div>
  {:else if !view || view.instances.length === 0}
    <div class="card grid place-items-center gap-3 p-10 text-center">
      <Plug class="size-8 text-slate-400" />
      <p class="max-w-md text-sm text-slate-400">
        No integrations yet. Add one to record the n8n workflow ctxforge should point at — n8n owns the connector and
        its credentials.
      </p>
      <button class="btn btn-primary" onclick={openAdd}><Plus class="size-4" /> Add integration</button>
    </div>
  {:else}
    <div class="grid gap-4 md:grid-cols-2 xl:grid-cols-3">
      {#each view.instances as inst (inst.id)}
        <section class="card space-y-3 p-5">
          <div class="flex items-start justify-between gap-2">
            <div class="min-w-0">
              <h2 class="truncate font-semibold">{nodeName(inst.node)}</h2>
              <p class="text-xs text-slate-400">{nodeOf(inst.node)?.category ?? 'n8n'}</p>
            </div>
            {#if nodeOf(inst.node)}
              <a
                class="inline-flex shrink-0 items-center gap-1 text-xs text-brand-500 hover:underline"
                href={nodeOf(inst.node)!.docs}
                target="_blank"
                rel="noreferrer"
              >
                Docs <ExternalLink class="size-3" />
              </a>
            {/if}
          </div>

          <dl class="space-y-1 text-xs">
            <div class="flex items-center justify-between gap-2">
              <dt class="text-slate-400">Workflow id</dt>
              <dd class="truncate font-mono">{inst.workflowId || '—'}</dd>
            </div>
            {#if inst.baseUrl}
              <div class="flex items-center justify-between gap-2">
                <dt class="text-slate-400">n8n base URL</dt>
                <dd class="truncate font-mono">{inst.baseUrl}</dd>
              </div>
            {/if}
            <div class="flex items-center justify-between gap-2">
              <dt class="text-slate-400">Parameters</dt>
              <dd>{Object.keys(inst.params ?? {}).length}</dd>
            </div>
          </dl>

          {#if inst.note}<p class="text-xs text-slate-400">{inst.note}</p>{/if}

          <div class="flex gap-2">
            <button class="btn btn-ghost text-xs" onclick={() => openEdit(inst)} disabled={busy}>Edit</button>
            <button class="btn btn-danger text-xs" onclick={() => remove(inst)} disabled={busy}>
              <Trash2 class="size-3" /> Remove
            </button>
          </div>
        </section>
      {/each}
    </div>
    <p class="text-xs text-slate-500">
      The registry is a plain file under <code class="rounded bg-slate-700/40 px-1">
        {view.directory}/registry.json
      </code>. ctxforge stores no credentials — they stay in n8n.
    </p>
  {/if}
</div>

<Dialog.Root bind:open={dialogOpen}>
  <Dialog.Content class="sm:max-w-lg">
    <Dialog.Title>{editingId ? 'Edit integration' : 'Add an integration'}</Dialog.Title>
    <Dialog.Description>
      Pick an n8n integration, then record the workflow id it lives in and any parameters it uses.
    </Dialog.Description>

    {#if !pickNodeID}
      <div class="relative">
        <Search class="pointer-events-none absolute top-1/2 left-2.5 size-4 -translate-y-1/2 text-slate-400" />
        <input
          class="field pl-8"
          placeholder="Search n8n integrations"
          bind:value={search}
          aria-label="Search integrations"
        />
      </div>
      <div class="max-h-72 space-y-1 overflow-y-auto">
        {#each filtered as node (node.id)}
          <button
            class="flex w-full cursor-pointer items-center justify-between gap-2 rounded-lg px-3 py-2 text-left text-sm transition hover:bg-slate-500/10"
            onclick={() => (pickNodeID = node.id)}
          >
            <span class="truncate">{node.name}</span>
            <span class="chip shrink-0 text-[0.65rem]">{node.category}</span>
          </button>
        {/each}
        {#if filtered.length === 0}
          <p class="p-2 text-sm text-slate-400">No integration matches “{search}”.</p>
        {/if}
      </div>
    {:else}
      <div class="space-y-3">
        <div class="flex items-center gap-2">
          <span class="chip">{nodeName(pickNodeID)}</span>
          {#if nodeOf(pickNodeID)}
            <a
              class="inline-flex items-center gap-1 text-xs text-brand-500 hover:underline"
              href={nodeOf(pickNodeID)!.docs}
              target="_blank"
              rel="noreferrer"
            >
              Docs <ExternalLink class="size-3" />
            </a>
          {/if}
          {#if !editingId}
            <button class="btn btn-ghost ml-auto px-2 py-1 text-xs" onclick={() => (pickNodeID = '')}>Change</button>
          {/if}
        </div>
        <label class="block space-y-1">
          <span class="text-xs uppercase tracking-wide text-slate-400">n8n workflow id</span>
          <input class="field font-mono" bind:value={workflowId} placeholder="e.g. 1712" />
        </label>
        <label class="block space-y-1">
          <span class="text-xs uppercase tracking-wide text-slate-400">n8n base URL (optional)</span>
          <input class="field" bind:value={baseUrl} placeholder="https://your-n8n.example.com" />
        </label>
        <div class="space-y-2">
          <div class="flex items-center justify-between">
            <span class="text-xs uppercase tracking-wide text-slate-400">Parameters</span>
            <button class="btn btn-ghost cursor-pointer px-2 py-1 text-xs" onclick={addRow}>
              <Plus class="size-3" /> Add parameter
            </button>
          </div>
          {#each rows as row (row.id)}
            <div class="flex gap-2">
              <input class="field" bind:value={row.k} placeholder="key" />
              <input class="field" bind:value={row.v} placeholder="value" />
              <button
                class="btn btn-ghost px-2 py-1"
                onclick={() => removeRow(rows.indexOf(row))}
                aria-label="Remove parameter"
              >
                <Trash2 class="size-3.5" />
              </button>
            </div>
          {/each}
          {#if rows.length === 0}
            <p class="text-xs text-slate-500">No parameters. Add any key/value the workflow needs.</p>
          {/if}
        </div>
        <label class="block space-y-1">
          <span class="text-xs uppercase tracking-wide text-slate-400">Note (optional)</span>
          <textarea class="field" rows="2" bind:value={note}></textarea>
        </label>
      </div>
    {/if}

    <footer class="flex justify-end gap-2">
      <Dialog.Close>
        {#snippet child({ props })}<button {...props} class="btn btn-ghost">Cancel</button>{/snippet}
      </Dialog.Close>
      {#if pickNodeID}
        <button class="btn btn-primary" onclick={submit} disabled={busy}>
          {busy ? 'Saving…' : editingId ? 'Save' : 'Add integration'}
        </button>
      {/if}
    </footer>
  </Dialog.Content>
</Dialog.Root>
