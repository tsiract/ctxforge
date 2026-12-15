<script lang="ts">
  import { api } from '../lib/api'
  import { app } from '../lib/app.svelte'
  import * as Dialog from '$lib/components/ui/dialog'
  import { Switch } from '$lib/components/ui/switch'
  import InfoTooltip from '../components/InfoTooltip.svelte'
  import Plug from '@lucide/svelte/icons/plug'
  import Search from '@lucide/svelte/icons/search'
  import Trash2 from '@lucide/svelte/icons/trash-2'
  import Eye from '@lucide/svelte/icons/eye'
  import EyeOff from '@lucide/svelte/icons/eye-off'
  import X from '@lucide/svelte/icons/x'
  import ExternalLink from '@lucide/svelte/icons/external-link'
  import { SvelteMap } from 'svelte/reactivity'
  import type { N8nInstance, N8nNode, N8nView } from '../lib/types'

  // Integrations are a catalog of n8n marketplace services shown as toggle
  // cards, disabled by default. ctxforge implements no connector of its own:
  // n8n owns the connector, its credentials and its triggers. Enabling a
  // service saves its node's typed parameters; the workflow id and the shared
  // n8n base URL are managed for the user, so neither is asked for here.
  let view = $state<N8nView | null>(null)
  let loading = $state(true)
  // The node currently mid-write, so only its switch shows a busy state.
  let busyId = $state('')

  let search = $state('')
  let enabledOnly = $state(false)

  // Parameter sheet.
  let sheetOpen = $state(false)
  let editing = $state<N8nNode | null>(null)
  let editingInst = $state<N8nInstance | null>(null)
  let form = $state<Record<string, string>>({})
  let note = $state('')
  // True when the sheet was opened by turning a switch on: saving enables it.
  let enableOnSave = $state(false)
  let revealed = $state<Record<string, boolean>>({})
  let saving = $state(false)

  async function load() {
    loading = true
    try {
      const next = await api.n8n()
      // A node with no parameters arrives as null in JSON; normalize it so the
      // typed list and paramSummary never read `.length` of null.
      next.catalog = next.catalog.map((n) => ({ ...n, params: n.params ?? [] }))
      view = next
    } catch (e) {
      app.toast((e as Error).message, 'error')
    } finally {
      loading = false
    }
  }
  void load()

  let instances = $derived(new Map((view?.instances ?? []).map((i) => [i.node, i])))
  function instanceOf(id: string): N8nInstance | undefined {
    return instances.get(id)
  }
  function isEnabled(id: string): boolean {
    return instanceOf(id)?.enabled ?? false
  }

  let enabledCount = $derived((view?.instances ?? []).filter((i) => i.enabled).length)

  let groups = $derived.by(() => {
    const q = search.trim().toLowerCase()
    const list = (view?.catalog ?? []).filter((n) => {
      if (enabledOnly && !isEnabled(n.id)) return false
      if (!q) return true
      return n.name.toLowerCase().includes(q) || n.category.toLowerCase().includes(q)
    })
    const by = new SvelteMap<string, N8nNode[]>()
    for (const n of list) {
      const arr = by.get(n.category)
      if (arr) arr.push(n)
      else by.set(n.category, [n])
    }
    return [...by.entries()].map(([category, nodes]) => ({ category, nodes }))
  })

  let missingRequired = $derived((editing?.params ?? []).filter((p) => p.required && !(form[p.key] ?? '').trim()))

  function paramSummary(node: N8nNode): string {
    const n = node.params.length
    return n === 0 ? 'No setup needed' : n === 1 ? '1 field' : `${n} fields`
  }

  async function onToggle(node: N8nNode, next: boolean) {
    const inst = instanceOf(node.id)
    // Enabling a service that was never configured opens its sheet first, so a
    // required field is filled before it can be on.
    if (next && !inst) {
      openSheet(node, null, true)
      return
    }
    if (!inst) return
    busyId = node.id
    try {
      const res = await api.toggleN8n(node.id, next)
      if (view) view.instances = res.instances
      app.toast(next ? `${node.name} enabled` : `${node.name} disabled`, 'success')
    } catch (e) {
      app.toast((e as Error).message, 'error')
    } finally {
      busyId = ''
    }
  }

  function openSheet(node: N8nNode, inst: N8nInstance | null, enable: boolean) {
    editing = node
    editingInst = inst
    const initial: Record<string, string> = {}
    for (const p of node.params) initial[p.key] = inst?.params?.[p.key] ?? ''
    form = initial
    note = inst?.note ?? ''
    enableOnSave = enable
    revealed = {}
    sheetOpen = true
  }

  async function save() {
    if (!editing || missingRequired.length > 0) return
    const params: Record<string, string> = {}
    for (const [k, v] of Object.entries(form)) {
      if (v.trim() !== '') params[k] = v
    }
    const enabled = enableOnSave || (editingInst?.enabled ?? false)
    saving = true
    try {
      const res = await api.addN8n({ node: editing.id, enabled, params, note })
      if (view) view.instances = res.instances
      sheetOpen = false
      app.toast(enabled ? `${editing.name} enabled` : `${editing.name} saved`, 'success')
    } catch (e) {
      app.toast((e as Error).message, 'error')
    } finally {
      saving = false
    }
  }

  async function removeCurrent() {
    if (!editingInst) return
    saving = true
    try {
      const res = await api.removeN8n(editingInst.id)
      if (view) view.instances = res.instances
      sheetOpen = false
      app.toast(`${editing?.name ?? 'Integration'} removed`, 'success')
    } catch (e) {
      app.toast((e as Error).message, 'error')
    } finally {
      saving = false
    }
  }
</script>

<div class="space-y-5">
  <header class="flex flex-wrap items-end justify-between gap-3">
    <div class="flex items-center gap-2">
      <h1 class="text-2xl font-semibold">Integrations</h1>
      <InfoTooltip
        text="Enable an n8n service and fill in its fields. ctxforge manages the workflow id and the shared n8n base URL for you, and stores no credentials — they stay in n8n."
      />
    </div>
    <p class="text-xs text-slate-400">
      {enabledCount} enabled
      {#if view?.n8nUrl}
        · n8n <a class="font-mono text-brand-500 hover:underline" href="/settings">{view.n8nUrl}</a>
      {/if}
    </p>
  </header>

  <div class="flex flex-wrap items-center gap-2">
    <div class="relative min-w-56 flex-1">
      <Search class="pointer-events-none absolute top-1/2 left-2.5 size-4 -translate-y-1/2 text-slate-400" />
      <input class="field field-icon" placeholder="Search services" bind:value={search} aria-label="Search services" />
    </div>
    <button
      class={enabledOnly ? 'chip chip-success cursor-pointer' : 'chip cursor-pointer'}
      aria-pressed={enabledOnly}
      onclick={() => (enabledOnly = !enabledOnly)}
    >
      Enabled only
    </button>
  </div>

  {#if loading}
    <div class="card p-6 text-slate-400">Loading…</div>
  {:else if groups.length === 0}
    <div class="card grid place-items-center gap-3 p-10 text-center">
      <Plug class="size-8 text-slate-400" />
      <p class="text-sm text-slate-400">
        {enabledOnly ? 'No services are enabled yet.' : `No service matches “${search}”.`}
      </p>
    </div>
  {:else}
    <div class="space-y-5">
      {#each groups as group (group.category)}
        <section class="space-y-2">
          <h2 class="px-1 text-xs font-semibold tracking-wider text-slate-500 uppercase">{group.category}</h2>
          <div class="grid gap-3 sm:grid-cols-2 xl:grid-cols-3">
            {#each group.nodes as node (node.id)}
              <div class="card flex items-center gap-3 p-3.5">
                <button
                  class="flex min-w-0 flex-1 cursor-pointer items-center gap-3 text-left"
                  onclick={() => openSheet(node, instanceOf(node.id) ?? null, false)}
                  aria-label={`Configure ${node.name}`}
                >
                  <span class="grid size-9 shrink-0 place-items-center rounded-lg bg-secondary text-brand-500">
                    <Plug class="size-4" />
                  </span>
                  <span class="min-w-0">
                    <span class="block truncate text-sm font-semibold">{node.name}</span>
                    <span class="block truncate text-xs text-slate-400">
                      {isEnabled(node.id) ? 'Enabled' : paramSummary(node)}
                    </span>
                  </span>
                </button>
                <Switch
                  checked={isEnabled(node.id)}
                  disabled={busyId === node.id}
                  aria-label={`${isEnabled(node.id) ? 'Disable' : 'Enable'} ${node.name}`}
                  onCheckedChange={(v: boolean) => onToggle(node, v)}
                />
              </div>
            {/each}
          </div>
        </section>
      {/each}
    </div>
  {/if}
</div>

<Dialog.Root bind:open={sheetOpen}>
  <Dialog.Content class="sheet">
    {#if editing}
      <div class="sheet-head">
        <div class="sheet-icon"><Plug class="size-4" /></div>
        <div class="min-w-0 flex-1">
          <div class="sheet-title truncate">{editing.name}</div>
          <div class="sheet-sub truncate">
            {editing.category}{editing.params.length ? ` · ${paramSummary(editing)}` : ''}
          </div>
        </div>
        <a class="sheet-x" href={editing.docs} target="_blank" rel="noreferrer" aria-label={`${editing.name} docs`}>
          <ExternalLink class="size-4" />
        </a>
        <Dialog.Close>
          {#snippet child({ props })}<button {...props} class="sheet-x" aria-label="Close">
              <X class="size-4" />
            </button>{/snippet}
        </Dialog.Close>
      </div>

      <div class="sheet-body space-y-4">
        {#each editing.params as p (p.key)}
          <label class="block space-y-1.5">
            <span class="sheet-label mb-0">
              {p.label}{#if p.required}<span class="text-brand-500"> *</span>{/if}
            </span>
            {#if p.type === 'select'}
              <select class="field" bind:value={form[p.key]}>
                <option value="">—</option>
                {#each p.options ?? [] as opt (opt)}
                  <option value={opt}>{opt}</option>
                {/each}
              </select>
            {:else if p.secret}
              <div class="relative">
                <input
                  class="field pr-10 font-mono"
                  type={revealed[p.key] ? 'text' : 'password'}
                  autocomplete="off"
                  placeholder={p.placeholder ?? ''}
                  bind:value={form[p.key]}
                />
                <button
                  type="button"
                  class="absolute top-1/2 right-2 grid size-7 -translate-y-1/2 cursor-pointer place-items-center rounded-md text-slate-400 hover:text-slate-200"
                  aria-label={revealed[p.key] ? 'Hide value' : 'Show value'}
                  onclick={() => (revealed[p.key] = !revealed[p.key])}
                >
                  {#if revealed[p.key]}<EyeOff class="size-4" />{:else}<Eye class="size-4" />{/if}
                </button>
              </div>
            {:else}
              <input
                class="field"
                type={p.type === 'number' ? 'number' : p.type === 'url' ? 'url' : 'text'}
                placeholder={p.placeholder ?? ''}
                bind:value={form[p.key]}
              />
            {/if}
            {#if p.help}<p class="mt-1 text-xs text-slate-500">{p.help}</p>{/if}
          </label>
        {/each}

        {#if editing.params.length === 0}
          <p class="text-sm text-slate-400">No fields to fill — just enable it.</p>
        {/if}

        <label class="block space-y-1.5">
          <span class="sheet-label mb-0">Note (optional)</span>
          <textarea class="field" rows="2" bind:value={note}></textarea>
        </label>
      </div>

      <div class="sheet-foot">
        {#if editingInst}
          <button class="btn btn-danger" onclick={removeCurrent} disabled={saving}>
            <Trash2 class="size-4" /> Remove
          </button>
        {/if}
        <span class="flex-1"></span>
        <Dialog.Close>
          {#snippet child({ props })}<button {...props} class="btn btn-ghost">Cancel</button>{/snippet}
        </Dialog.Close>
        <button class="btn btn-primary" onclick={save} disabled={saving || missingRequired.length > 0}>
          {saving ? 'Saving…' : enableOnSave ? 'Enable' : 'Save'}
        </button>
      </div>
    {/if}
  </Dialog.Content>
</Dialog.Root>
