<script lang="ts">
  import { api } from '../lib/api'
  import { app } from '../lib/app.svelte'
  import Drawer from '../components/Drawer.svelte'
  import type { ModelEntry, Settings } from '../lib/types'

  type ProviderForm = Pick<Settings, 'ollamaUrl' | 'ocrEngine'>
  type OcrMeta = Pick<Settings, 'plainOcrReady' | 'plainOcrNote'>

  // The managed AI models are a normal CRUD table; the provider/OCR engine are
  // plain scalar settings shown above it.
  let models = $state<ModelEntry[]>([])
  let provider = $state<ProviderForm>({ ollamaUrl: '', ocrEngine: 'plain' })
  let meta = $state<OcrMeta>({ plainOcrReady: true, plainOcrNote: '' })
  let loading = $state(true)
  let savingProvider = $state(false)
  let busy = $state(false)

  // Row editor / delete confirmation are right-side drawer sheets.
  type Draft = { id: string; kind: string; name: string; is_default: boolean }
  let draft = $state<Draft | null>(null)
  let deleting = $state<ModelEntry | null>(null)

  const kinds: { value: string; label: string }[] = [
    { value: 'embedding', label: 'Embedding' },
    { value: 'chat', label: 'Chat' },
    { value: 'vision', label: 'Vision (OCR)' }
  ]

  function kindLabel(kind: string): string {
    return kinds.find((k) => k.value === kind)?.label ?? kind
  }

  async function load() {
    loading = true
    try {
      const [s, catalogue] = await Promise.all([api.settings(), api.aiModels()])
      provider = { ollamaUrl: s.ollamaUrl ?? '', ocrEngine: s.ocrEngine ?? 'plain' }
      meta = { plainOcrReady: s.plainOcrReady, plainOcrNote: s.plainOcrNote }
      models = catalogue.models
      app.settings = { ollamaUrl: s.ollamaUrl, embeddingModel: s.embeddingModel, chatModel: s.chatModel }
    } catch (e) {
      app.toast((e as Error).message, 'error')
    } finally {
      loading = false
    }
  }
  void load()

  async function saveProvider() {
    savingProvider = true
    try {
      const s = await api.saveSettings({ ollamaUrl: provider.ollamaUrl, ocrEngine: provider.ocrEngine })
      meta = { plainOcrReady: s.plainOcrReady, plainOcrNote: s.plainOcrNote }
      app.settings = { ollamaUrl: s.ollamaUrl, embeddingModel: s.embeddingModel, chatModel: s.chatModel }
      app.toast('Settings saved', 'success')
    } catch (e) {
      app.toast((e as Error).message, 'error')
    } finally {
      savingProvider = false
    }
  }

  function addModel() {
    draft = { id: '', kind: 'chat', name: '', is_default: models.every((m) => m.kind !== 'chat') }
  }

  function editModel(m: ModelEntry) {
    draft = { id: m.id, kind: m.kind, name: m.name, is_default: m.is_default }
  }

  async function saveModel() {
    if (!draft) return
    busy = true
    try {
      const catalogue = await api.saveAiModel({
        id: draft.id || undefined,
        kind: draft.kind,
        name: draft.name.trim(),
        is_default: draft.is_default
      })
      models = catalogue.models
      draft = null
      app.toast('Model saved', 'success')
    } catch (e) {
      app.toast((e as Error).message, 'error')
    } finally {
      busy = false
    }
  }

  async function setDefault(m: ModelEntry) {
    busy = true
    try {
      const catalogue = await api.setAiModelDefault(m.id)
      models = catalogue.models
      app.toast(`${m.name} is now the default ${kindLabel(m.kind).toLowerCase()} model`, 'success')
    } catch (e) {
      app.toast((e as Error).message, 'error')
    } finally {
      busy = false
    }
  }

  async function confirmDelete() {
    if (!deleting) return
    busy = true
    try {
      await api.deleteAiModel(deleting.id)
      models = models.filter((m) => m.id !== deleting?.id)
      deleting = null
      app.toast('Model deleted', 'success')
    } catch (e) {
      app.toast((e as Error).message, 'error')
    } finally {
      busy = false
    }
  }

  let draftValid = $derived(!!draft && draft.name.trim().length > 0)
</script>

<div class="space-y-6">
  <header class="flex flex-wrap items-end justify-between gap-3">
    <div>
      <h1 class="text-2xl font-semibold">Settings</h1>
      <p class="text-sm text-slate-400">Local configuration. Nothing here leaves this machine.</p>
    </div>
    <button class="btn btn-primary" onclick={addModel}>+ Add model</button>
  </header>

  <!-- Managed AI models: a normal CRUD table. -->
  <section class="card overflow-hidden">
    <div class="flex flex-wrap items-center justify-between gap-2 border-b p-5" style="border-color: var(--border)">
      <div>
        <h2 class="font-semibold">AI models</h2>
        <p class="text-sm text-slate-400">
          The embeddings, chat and vision models ctxforge may use. One default per kind.
        </p>
      </div>
      <span class="chip">{models.length} models</span>
    </div>

    {#if loading}
      <p class="p-5 text-sm text-slate-400">Loading…</p>
    {:else if models.length === 0}
      <p class="p-5 text-sm text-slate-400">No models yet. Use “Add model” to register one.</p>
    {:else}
      <div class="overflow-x-auto">
        <table class="admin-table">
          <thead>
            <tr>
              <th>Kind</th>
              <th>Model</th>
              <th>Default</th>
              <th class="text-right">Actions</th>
            </tr>
          </thead>
          <tbody>
            {#each models as m (m.id)}
              <tr>
                <td><span class="chip">{kindLabel(m.kind)}</span></td>
                <td class="font-medium">{m.name}</td>
                <td>
                  {#if m.is_default}
                    <span class="chip chip-success">default</span>
                  {:else}
                    <button class="btn btn-ghost text-xs" onclick={() => setDefault(m)} disabled={busy}>
                      Set default
                    </button>
                  {/if}
                </td>
                <td>
                  <div class="flex justify-end gap-2">
                    <button class="btn btn-ghost text-xs" onclick={() => editModel(m)}>Edit</button>
                    <button class="btn btn-danger text-xs" onclick={() => (deleting = m)}>Delete</button>
                  </div>
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    {/if}
  </section>

  <!-- Provider + OCR: scalar settings. -->
  <section class="card max-w-2xl space-y-4 p-5">
    <div>
      <h2 class="font-semibold">Provider &amp; OCR</h2>
      <p class="text-sm text-slate-400">Where embeddings and chat come from, and how images become text.</p>
    </div>

    <label class="block space-y-1">
      <span class="text-xs uppercase tracking-wide text-slate-400">Ollama URL</span>
      <input class="field" bind:value={provider.ollamaUrl} placeholder="http://localhost:11434" />
    </label>

    <div class="block space-y-1">
      <span class="text-xs uppercase tracking-wide text-slate-400">Image OCR engine</span>
      <div class="grid gap-3 sm:grid-cols-2">
        <button
          type="button"
          class="card p-4 text-left transition {provider.ocrEngine === 'plain'
            ? 'ring-2 ring-brand-500'
            : 'hover:border-brand-500/40'}"
          onclick={() => (provider.ocrEngine = 'plain')}
        >
          <div class="flex items-center justify-between">
            <span class="font-medium">Image to text only</span>
            {#if meta.plainOcrReady}<span class="chip chip-success">ready</span>{:else}<span class="chip chip-warn">
                missing tesseract
              </span>{/if}
          </div>
          <p class="mt-1 text-xs text-slate-400">Fast, local OCR (tesseract). Extracts literal text from images.</p>
        </button>

        <button
          type="button"
          class="card p-4 text-left transition {provider.ocrEngine === 'vision'
            ? 'ring-2 ring-brand-500'
            : 'hover:border-brand-500/40'}"
          onclick={() => (provider.ocrEngine = 'vision')}
        >
          <div class="font-medium">Vision AI model</div>
          <p class="mt-1 text-xs text-slate-400">Uses the default “Vision” model above. Describes layout/UI too.</p>
        </button>
      </div>
    </div>

    {#if provider.ocrEngine === 'plain'}
      <p class="rounded-lg border border-amber-400/30 bg-amber-400/10 p-3 text-xs text-slate-300">
        {meta.plainOcrNote ||
          'Image-to-text only. Good for reading literal text, but it cannot explain how a UI looks. Use a vision model for that.'}
      </p>
    {/if}

    <button class="btn btn-primary" onclick={saveProvider} disabled={savingProvider}>
      {savingProvider ? 'Saving…' : 'Save settings'}
    </button>
  </section>

  <section class="card max-w-2xl space-y-2 p-5 text-sm text-slate-400">
    <h2 class="font-semibold text-slate-200">Server</h2>
    <p>Binding: {app.local ? 'localhost only' : app.host}</p>
    <p>Session: {app.needsPin ? 'PIN protected' : 'open on localhost'}</p>
    <p class="text-xs text-slate-500">
      Start with <code>ctxforge serve</code>. To expose on the network, pass <code>--host 0.0.0.0</code>: the UI PIN is
      prompted at startup (or set <code>CTXFORGE_PIN</code> in <code>ctxforge.env</code>), and machine clients need
      <code>--key</code>.
    </p>
  </section>
</div>

<!-- Row editor -->
<Drawer
  open={draft !== null}
  title={draft?.id ? 'Edit model' : 'Add model'}
  subtitle="A managed AI model row."
  onclose={() => (draft = null)}
>
  {#if draft}
    <form
      class="space-y-4"
      onsubmit={(e) => {
        e.preventDefault()
        if (draftValid) void saveModel()
      }}
    >
      <label class="block space-y-1">
        <span class="text-xs uppercase tracking-wide text-slate-400">Kind</span>
        <select class="field" bind:value={draft.kind}>
          {#each kinds as k (k.value)}
            <option value={k.value}>{k.label}</option>
          {/each}
        </select>
      </label>
      <label class="block space-y-1">
        <span class="text-xs uppercase tracking-wide text-slate-400">Model name</span>
        <input class="field" bind:value={draft.name} placeholder="e.g. nomic-embed-text" />
      </label>
      <label class="flex items-center gap-2 text-sm">
        <input type="checkbox" bind:checked={draft.is_default} />
        Make this the default {kindLabel(draft.kind).toLowerCase()} model
      </label>
    </form>
  {/if}
  {#snippet footer()}
    <button class="btn btn-ghost" onclick={() => (draft = null)}>Cancel</button>
    <button class="btn btn-primary" onclick={saveModel} disabled={busy || !draftValid}>
      {busy ? 'Saving…' : 'Save model'}
    </button>
  {/snippet}
</Drawer>

<!-- Delete confirmation -->
<Drawer
  open={deleting !== null}
  title="Delete model"
  subtitle="This removes the row from the local catalogue."
  onclose={() => (deleting = null)}
>
  <p class="text-sm text-slate-300">
    Delete <span class="font-semibold">{deleting?.name}</span> ({deleting ? kindLabel(deleting.kind) : ''})? This cannot
    be undone.
  </p>
  {#snippet footer()}
    <button class="btn btn-ghost" onclick={() => (deleting = null)}>Cancel</button>
    <button class="btn btn-danger" onclick={confirmDelete} disabled={busy}>
      {busy ? 'Deleting…' : 'Delete'}
    </button>
  {/snippet}
</Drawer>
