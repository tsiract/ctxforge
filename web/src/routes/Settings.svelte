<script lang="ts">
  import { api } from '../lib/api'
  import { app } from '../lib/app.svelte'
  import type { Settings } from '../lib/types'

  type SettingsForm = Pick<Settings, 'ollamaUrl' | 'embeddingModel' | 'chatModel' | 'ocrEngine' | 'ocrModel'>
  type OcrMeta = Pick<Settings, 'plainOcrReady' | 'plainOcrNote'>

  let form = $state<SettingsForm>({
    ollamaUrl: '',
    embeddingModel: '',
    chatModel: '',
    ocrEngine: 'plain',
    ocrModel: ''
  })
  let meta = $state<OcrMeta>({ plainOcrReady: true, plainOcrNote: '' })
  let loading = $state(true)
  let saving = $state(false)

  async function load() {
    loading = true
    try {
      const s = await api.settings()
      form = {
        ollamaUrl: s.ollamaUrl ?? '',
        embeddingModel: s.embeddingModel ?? '',
        chatModel: s.chatModel ?? '',
        ocrEngine: s.ocrEngine ?? 'plain',
        ocrModel: s.ocrModel ?? ''
      }
      meta = { plainOcrReady: s.plainOcrReady, plainOcrNote: s.plainOcrNote }
      app.settings = form
    } catch (e) {
      app.toast((e as Error).message, 'error')
    } finally {
      loading = false
    }
  }
  void load()

  async function save() {
    saving = true
    try {
      const s = await api.saveSettings(form)
      meta = { plainOcrReady: s.plainOcrReady, plainOcrNote: s.plainOcrNote }
      app.settings = form
      app.toast('Settings saved', 'success')
    } catch (e) {
      app.toast((e as Error).message, 'error')
    } finally {
      saving = false
    }
  }
</script>

<div class="space-y-6">
  <header>
    <h1 class="text-2xl font-semibold">Settings</h1>
    <p class="text-sm text-slate-400">Local configuration. Nothing here leaves this machine.</p>
  </header>

  {#if loading}
    <div class="card p-6 text-slate-400">Loading…</div>
  {:else}
    <section class="card max-w-2xl space-y-4 p-5">
      <h2 class="font-semibold">AI models</h2>
      <label class="block space-y-1">
        <span class="text-xs uppercase tracking-wide text-slate-400">Ollama URL</span>
        <input class="field" bind:value={form.ollamaUrl} placeholder="http://localhost:11434" />
      </label>
      <label class="block space-y-1">
        <span class="text-xs uppercase tracking-wide text-slate-400">Default embedding model</span>
        <input class="field" bind:value={form.embeddingModel} placeholder="nomic-embed-text" />
      </label>
      <label class="block space-y-1">
        <span class="text-xs uppercase tracking-wide text-slate-400">Default chat model</span>
        <input class="field" bind:value={form.chatModel} placeholder="llama3.1" />
        <span class="text-xs text-slate-400">Queued answers are submitted to this model.</span>
      </label>
      <button class="btn btn-primary" onclick={save} disabled={saving}>{saving ? 'Saving…' : 'Save settings'}</button>
    </section>

    <section class="card max-w-2xl space-y-4 p-5">
      <div>
        <h2 class="font-semibold">Image OCR</h2>
        <p class="text-sm text-slate-400">How uploaded images are turned into searchable text.</p>
      </div>

      <div class="grid gap-3 sm:grid-cols-2">
        <button
          type="button"
          class="card p-4 text-left transition {form.ocrEngine === 'plain'
            ? 'ring-2 ring-brand-500'
            : 'hover:border-brand-500/40'}"
          onclick={() => (form.ocrEngine = 'plain')}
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
          class="card p-4 text-left transition {form.ocrEngine === 'vision'
            ? 'ring-2 ring-brand-500'
            : 'hover:border-brand-500/40'}"
          onclick={() => (form.ocrEngine = 'vision')}
        >
          <div class="font-medium">Vision AI model</div>
          <p class="mt-1 text-xs text-slate-400">Ollama vision model. Also describes layout/UI, not just text.</p>
        </button>
      </div>

      {#if form.ocrEngine === 'plain'}
        <p class="rounded-lg border border-amber-400/30 bg-amber-400/10 p-3 text-xs text-slate-300">
          {meta.plainOcrNote ||
            'Image-to-text only. Good for reading literal text, but it cannot explain how a UI looks. Use a vision model for that.'}
        </p>
      {/if}

      {#if form.ocrEngine === 'vision'}
        <label class="block space-y-1">
          <span class="text-xs uppercase tracking-wide text-slate-400">Vision model</span>
          <input class="field" bind:value={form.ocrModel} placeholder="llava" />
        </label>
      {/if}

      <button class="btn btn-primary" onclick={save} disabled={saving}>{saving ? 'Saving…' : 'Save settings'}</button>
    </section>

    <section class="card max-w-2xl space-y-2 p-5 text-sm text-slate-400">
      <h2 class="font-semibold text-slate-200">Server</h2>
      <p>Binding: {app.local ? 'localhost only' : app.host}</p>
      <p>Session: {app.needsPin ? 'PIN protected' : 'open on localhost'}</p>
      <p class="text-xs text-slate-500">
        Start with <code>ctxforge serve</code>. To expose on the network, pass <code>--host 0.0.0.0</code>: the UI PIN
        is prompted at startup (or set <code>CTXFORGE_PIN</code> in <code>ctxforge.env</code>), and machine clients need
        <code>--key</code>.
      </p>
    </section>
  {/if}
</div>
