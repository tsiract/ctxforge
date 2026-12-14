<script lang="ts">
  import { api } from '../lib/api'
  import { app } from '../lib/app.svelte'
  import type { Settings } from '../lib/types'
  import InfoTooltip from '../components/InfoTooltip.svelte'

  type SettingsForm = Pick<
    Settings,
    'llmUrl' | 'embeddingModel' | 'chatModel' | 'ocrEngine' | 'ocrModel' | 'ocrCloudUrl' | 'ocrCloudModel' | 'n8nUrl'
  >
  type OcrMeta = Pick<Settings, 'plainOcrReady' | 'plainOcrNote' | 'cloudOcrReady' | 'hasOcrCloudKey'>

  let form = $state<SettingsForm>({
    llmUrl: '',
    embeddingModel: '',
    chatModel: '',
    ocrEngine: 'plain',
    ocrModel: '',
    ocrCloudUrl: '',
    ocrCloudModel: '',
    n8nUrl: ''
  })
  let meta = $state<OcrMeta>({
    plainOcrReady: true,
    plainOcrNote: '',
    cloudOcrReady: false,
    hasOcrCloudKey: false
  })
  // The cloud API key is a write-only secret: it is never read back from the
  // server, and an empty value keeps the stored one.
  let cloudKey = $state('')
  let loading = $state(true)
  let saving = $state(false)

  function metaOf(s: Settings): OcrMeta {
    return {
      plainOcrReady: s.plainOcrReady,
      plainOcrNote: s.plainOcrNote,
      cloudOcrReady: s.cloudOcrReady,
      hasOcrCloudKey: s.hasOcrCloudKey
    }
  }

  async function load() {
    loading = true
    try {
      const s = await api.settings()
      form = {
        llmUrl: s.llmUrl ?? '',
        embeddingModel: s.embeddingModel ?? '',
        chatModel: s.chatModel ?? '',
        ocrEngine: s.ocrEngine ?? 'plain',
        ocrModel: s.ocrModel ?? '',
        ocrCloudUrl: s.ocrCloudUrl ?? '',
        ocrCloudModel: s.ocrCloudModel ?? '',
        n8nUrl: s.n8nUrl ?? ''
      }
      meta = metaOf(s)
      app.settings = { llmUrl: form.llmUrl, embeddingModel: form.embeddingModel, chatModel: form.chatModel }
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
      const s = await api.saveSettings({ ...form, ocrCloudKey: cloudKey })
      meta = metaOf(s)
      cloudKey = ''
      app.settings = { llmUrl: form.llmUrl, embeddingModel: form.embeddingModel, chatModel: form.chatModel }
      app.toast('Settings saved', 'success')
    } catch (e) {
      app.toast((e as Error).message, 'error')
    } finally {
      saving = false
    }
  }
</script>

<div class="space-y-6">
  <header class="flex items-center gap-2">
    <h1 class="text-2xl font-semibold">Settings</h1>
    <InfoTooltip text="Local configuration. Nothing here leaves this machine." />
  </header>

  {#if loading}
    <div class="card p-6 text-slate-400">Loading…</div>
  {:else}
    <section class="card max-w-2xl space-y-4 p-5">
      <h2 class="font-semibold">AI models</h2>
      <label class="block space-y-1">
        <span class="text-xs uppercase tracking-wide text-slate-400">Local LLM URL</span>
        <input class="field" bind:value={form.llmUrl} placeholder="http://localhost:11434" />
        <span class="text-xs text-slate-400">
          Any server that speaks the Ollama HTTP API works — Ollama, llama.cpp, LM Studio, LocalAI and others.
        </span>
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
      <div class="flex items-center gap-2">
        <h2 class="font-semibold">Automation (n8n)</h2>
        <InfoTooltip
          text="The n8n base URL every integration on the Integrations page runs against. ctxforge generates the per-service workflow id for you and stores no n8n credentials."
        />
      </div>
      <label class="block space-y-1">
        <span class="text-xs uppercase tracking-wide text-slate-400">n8n base URL</span>
        <input class="field" bind:value={form.n8nUrl} placeholder="http://localhost:5678" />
        <span class="text-xs text-slate-400">
          Where your own n8n runs. Integrations point here; no secrets live in ctxforge.
        </span>
      </label>
      <button class="btn btn-primary" onclick={save} disabled={saving}>{saving ? 'Saving…' : 'Save settings'}</button>
    </section>

    <section class="card max-w-2xl space-y-4 p-5">
      <div class="flex items-center gap-2">
        <h2 class="font-semibold">Image OCR</h2>
        <InfoTooltip text="How uploaded images are turned into searchable text." />
      </div>

      <div class="grid gap-3 sm:grid-cols-3">
        <button
          type="button"
          class="card p-4 text-left transition {form.ocrEngine === 'plain'
            ? 'ring-2 ring-brand-500'
            : 'hover:border-brand-500/40'}"
          onclick={() => (form.ocrEngine = 'plain')}
        >
          <div class="flex items-center justify-between">
            <span class="font-medium">Image to text</span>
            {#if meta.plainOcrReady}<span class="chip chip-success">ready</span>{:else}<span class="chip chip-warn">
                missing tesseract
              </span>{/if}
          </div>
          <p class="mt-1 text-xs text-slate-400">Fast, local OCR (tesseract). Extracts literal text only.</p>
        </button>

        <button
          type="button"
          class="card p-4 text-left transition {form.ocrEngine === 'vision'
            ? 'ring-2 ring-brand-500'
            : 'hover:border-brand-500/40'}"
          onclick={() => (form.ocrEngine = 'vision')}
        >
          <div class="font-medium">Local vision model</div>
          <p class="mt-1 text-xs text-slate-400">Your local LLM's vision model. Describes layout/UI, not just text.</p>
        </button>

        <button
          type="button"
          class="card p-4 text-left transition {form.ocrEngine === 'cloud'
            ? 'ring-2 ring-brand-500'
            : 'hover:border-brand-500/40'}"
          onclick={() => (form.ocrEngine = 'cloud')}
        >
          <div class="flex items-center justify-between">
            <span class="font-medium">Paid vision service</span>
            {#if meta.cloudOcrReady}<span class="chip chip-success">ready</span>{/if}
          </div>
          <p class="mt-1 text-xs text-slate-400">
            A cloud vision API you configure. Uploaded images leave this machine.
          </p>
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

      {#if form.ocrEngine === 'cloud'}
        <p class="rounded-lg border border-amber-400/30 bg-amber-400/10 p-3 text-xs text-slate-300">
          The image is sent to the service below, which you configure and pay for. Context Forge sends it nowhere else.
          Any OpenAI-compatible chat-completions endpoint works (OpenAI, Azure OpenAI, OpenRouter, …).
        </p>
        <label class="block space-y-1">
          <span class="text-xs uppercase tracking-wide text-slate-400">Service base URL</span>
          <input class="field" bind:value={form.ocrCloudUrl} placeholder="https://api.openai.com/v1" />
        </label>
        <label class="block space-y-1">
          <span class="text-xs uppercase tracking-wide text-slate-400">
            API key {meta.hasOcrCloudKey ? '(stored — leave blank to keep)' : ''}
          </span>
          <input class="field" type="password" bind:value={cloudKey} placeholder="••••••••" />
        </label>
        <label class="block space-y-1">
          <span class="text-xs uppercase tracking-wide text-slate-400">Vision model</span>
          <input class="field" bind:value={form.ocrCloudModel} placeholder="gpt-4o-mini" />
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
