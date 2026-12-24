<script lang="ts">
  // The service inventory: every third-party service the analysis found, plus
  // the user's note and the replacement they want for it. The analysis records
  // what it observed (service, responsibility, evidence); the note and the
  // replacement are the user's own decision and are never invented. Those
  // decisions are first-class input to "Re-write to" — the hand-off brief
  // carries them so a migration honours e.g. "mailgun → AWS SES".
  import { api } from '../lib/api'
  import { app } from '../lib/app.svelte'
  import InfoTooltip from '../components/InfoTooltip.svelte'
  import ConfigSheet from '../components/ConfigSheet.svelte'
  import Plus from '@lucide/svelte/icons/plus'
  import Boxes from '@lucide/svelte/icons/boxes'
  import Trash2 from '@lucide/svelte/icons/trash-2'
  import Pencil from '@lucide/svelte/icons/pencil'
  import ArrowRight from '@lucide/svelte/icons/arrow-right'
  import type { InventoryEntry, InventoryView } from '../lib/types'

  let view = $state<InventoryView | null>(null)
  let loading = $state(true)
  let busy = $state(false)

  // Document deletion confirmation
  let deleteEntryId = $state<string | null>(null)
  let deleteEntryOpen = $state(false)

  function confirmRemove(entry: InventoryEntry) {
    deleteEntryId = entry.id
    deleteEntryOpen = true
  }

  async function executeRemove() {
    if (!deleteEntryId) return
    busy = true
    try {
      await api.removeInventory(deleteEntryId)
      app.toast('Service removed', 'success')
      await load()
    } catch (e) {
      app.toast((e as Error).message, 'error')
    } finally {
      busy = false
      deleteEntryId = null
      deleteEntryOpen = false
    }
  }

  // Add/edit sheet state. A blank editingId adds; a set id edits in place.
  let sheetOpen = $state(false)
  let editingId = $state('')
  let service = $state('')
  let responsibility = $state('')
  let source = $state('')
  let note = $state('')
  let replacement = $state('')

  async function load() {
    loading = true
    try {
      view = await api.inventory()
    } catch (e) {
      app.toast((e as Error).message, 'error')
    } finally {
      loading = false
    }
  }
  void load()

  function resetForm() {
    editingId = ''
    service = ''
    responsibility = ''
    source = ''
    note = ''
    replacement = ''
  }

  function openAdd() {
    resetForm()
    sheetOpen = true
  }

  function openEdit(entry: InventoryEntry) {
    editingId = entry.id
    service = entry.service
    responsibility = entry.responsibility ?? ''
    source = entry.source ?? ''
    note = entry.note ?? ''
    replacement = entry.replacement ?? ''
    sheetOpen = true
  }

  async function submit() {
    if (!service.trim()) return
    const editing = !!editingId
    busy = true
    try {
      await api.saveInventory({
        id: editingId || undefined,
        service,
        responsibility,
        source,
        note,
        replacement
      })
      sheetOpen = false
      resetForm()
      app.toast(editing ? 'Service updated' : 'Service added', 'success')
      await load()
    } catch (e) {
      app.toast((e as Error).message, 'error')
    } finally {
      busy = false
    }
  }

  async function remove(entry: InventoryEntry) {
    confirmRemove(entry)
  }
</script>

<div class="space-y-6">
  <header class="flex flex-wrap items-start justify-between gap-3">
    <div class="flex items-center gap-2">
      <h1 class="text-2xl font-semibold">Service inventory</h1>
      <InfoTooltip
        text="Third-party services the analysis found and how each should be replaced. Your note and replacement are your own decisions — they are carried into the “Re-write to” hand-off so a migration honours them."
      />
    </div>
    <button class="btn btn-primary" onclick={openAdd}>
      <Plus class="size-4" /> Add service
    </button>
  </header>

  {#if loading}
    <div class="card p-6 text-slate-400">Loading inventory…</div>
  {:else if !view || view.entries.length === 0}
    <div class="card grid place-items-center gap-3 p-10 text-center">
      <Boxes class="size-8 text-slate-400" />
      <p class="max-w-md text-sm text-slate-400">
        No services recorded yet. The analysis adds the third-party services it observes; you can add one yourself and
        leave a note on how it should be replaced.
      </p>
    </div>
  {:else}
    <div class="grid gap-4 md:grid-cols-2 xl:grid-cols-3">
      {#each view.entries as entry (entry.id)}
        <section class="card flex flex-col gap-3 p-5">
          <div class="flex items-start justify-between gap-2">
            <h2 class="min-w-0 truncate font-semibold">{entry.service}</h2>
            {#if entry.replacement}
              <span class="chip chip-success shrink-0" title="Replacement you chose">
                <ArrowRight class="size-3" />
                {entry.replacement}
              </span>
            {:else}
              <span class="chip chip-warn shrink-0">no replacement yet</span>
            {/if}
          </div>

          {#if entry.responsibility}
            <p class="text-sm text-slate-300">{entry.responsibility}</p>
          {/if}

          {#if entry.source}
            <p class="truncate font-mono text-xs text-slate-500" title={entry.source}>evidence: {entry.source}</p>
          {/if}

          {#if entry.note}
            <p class="rounded-lg border border-[var(--border)] bg-[var(--surface-2)] p-2 text-xs text-slate-400">{entry.note}</p>
          {:else}
            <p class="text-xs text-slate-500 italic">No note yet — add one to record how this should be handled.</p>
          {/if}

          <div class="mt-auto flex gap-2 pt-1">
            <button class="btn btn-ghost text-xs" onclick={() => openEdit(entry)} disabled={busy}>
              <Pencil class="size-3" /> Edit
            </button>
            <button class="btn btn-danger text-xs" onclick={() => confirmRemove(entry)} disabled={busy}>
              <Trash2 class="size-3" /> Remove
            </button>
          </div>
        </section>
      {/each}
    </div>
    <p class="text-xs text-slate-500">
      The inventory is a plain file under <code class="rounded bg-[var(--surface-2)] px-1">
        {view.directory}/services.json
      </code>. No credentials or endpoints are stored.
    </p>
  {/if}
</div>

<ConfigSheet
  bind:open={sheetOpen}
  title={editingId ? 'Edit service' : 'Add a service'}
  description="Record what the service does and the replacement you want. Your note and replacement feed “Re-write to”."
>
  {#snippet icon()}<Boxes class="size-4" />{/snippet}

  <div class="space-y-4 py-2">
    <label class="block space-y-1.5">
      <span class="sheet-label mb-0">Service</span>
      <input class="field" bind:value={service} placeholder="e.g. Mailgun" />
    </label>
    <label class="block space-y-1.5">
      <span class="sheet-label mb-0">What it does</span>
      <input class="field" bind:value={responsibility} placeholder="e.g. transactional email delivery" />
    </label>
    <label class="block space-y-1.5">
      <span class="sheet-label mb-0">Evidence (file or fact)</span>
      <input class="field font-mono text-xs" bind:value={source} placeholder="e.g. internal/mail/mailgun.go" />
    </label>
    <label class="block space-y-1.5">
      <span class="sheet-label mb-0">Your note</span>
      <textarea
        class="field h-24 resize-none"
        bind:value={note}
        placeholder="e.g. Prefer to move this to AWS SES when we rewrite."></textarea>
    </label>
    <label class="block space-y-1.5">
      <span class="sheet-label mb-0">Replacement you want</span>
      <input class="field" bind:value={replacement} placeholder="e.g. AWS SES" />
    </label>
  </div>

  {#snippet footer()}
    <button class="btn btn-ghost flex-1 justify-center" onclick={() => (sheetOpen = false)}>Cancel</button>
    <button class="btn btn-primary flex-1 justify-center" onclick={submit} disabled={busy || !service.trim()}>
      {busy ? 'Saving…' : editingId ? 'Save' : 'Add service'}
    </button>
  {/snippet}
</ConfigSheet>

<ConfigSheet
  bind:open={deleteEntryOpen}
  title="Remove Service"
  description="Are you sure you want to remove this service from the inventory?"
>
  {#snippet icon()}<Trash2 class="size-4" />{/snippet}
  
  <div class="text-sm text-slate-400">
    <p>This will permanently remove this service record. This action cannot be undone.</p>
  </div>

  {#snippet footer()}
    <button class="btn btn-ghost flex-1" onclick={() => (deleteEntryOpen = false)}>Cancel</button>
    <button class="btn btn-danger flex-1" onclick={executeRemove}>Remove</button>
  {/snippet}
</ConfigSheet>
