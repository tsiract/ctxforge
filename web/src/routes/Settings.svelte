<script lang="ts">
  import { api } from '../lib/api'
  import { app } from '../lib/app.svelte'
  import type { AiActionSetting, AiWay, PromptTool, Settings } from '../lib/types'
  import InfoTooltip from '../components/InfoTooltip.svelte'
  import SearchSelect from '../lib/components/SearchSelect.svelte'
  import ConfigSheet from '../components/ConfigSheet.svelte'
  import Trash2 from '@lucide/svelte/icons/trash-2'

  type SettingsForm = Pick<
    Settings,
    'llmUrl' | 'embeddingModel' | 'chatModel' | 'ocrEngine' | 'ocrModel' | 'ocrCloudUrl' | 'ocrCloudModel' | 'n8nUrl'
  >
  type OcrMeta = Pick<Settings, 'plainOcrReady' | 'plainOcrNote' | 'cloudOcrReady' | 'hasOcrCloudKey'>

  // The actions a way can be mapped to. "analyze" runs on any way; the prompt
  // idiom and the re-write agent need an agent way, because a Local LLM has no
  // tool idiom and cannot drive the rewrite scheduler.
  const ACTIONS: { id: string; label: string; agentOnly: boolean }[] = [
    { id: 'analyze', label: 'Analyze & Prompt — run', agentOnly: false },
    { id: 'prompt', label: 'Analyze & Prompt — prompt idiom', agentOnly: true },
    { id: 'rewrite', label: 'Re-write to — agent', agentOnly: true }
  ]

  // The reasoning effort ctxforge offers. Only these three are documented by
  // both Claude Code and Codex, so a choice here is always accepted by a tool.
  const EFFORTS = ['low', 'medium', 'high'] as const

  // The in-page section index, so a long page stays easy to navigate.
  const SECTIONS: { id: string; label: string }[] = [
    { id: 'ai-ways', label: 'AI ways' },
    { id: 'models', label: 'Models' },
    { id: 'automation', label: 'Automation' },
    { id: 'ocr', label: 'Image OCR' },
    { id: 'server', label: 'Server' }
  ]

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

  // The centralized AI-way configuration. The pages read the same payload, so
  // what is set here is exactly what Analyze & Prompt and Re-write to run with.
  let ways = $state<AiWay[]>([])
  let defaultWay = $state('')
  let mapping = $state<Record<string, string>>({})
  // Per-action settings under "Map actions to ways": the reasoning effort each
  // action's agent runs with and, for the analyze action, the knowledge-base
  // (RAG) augmentation. Kept here so a run needs no per-page configuration.
  let actions = $state<Record<string, AiActionSetting>>({})
  let agentTools = $state<PromptTool[]>([])

  let loading = $state(true)
  let saving = $state(false)

  // Confirmation state for deleting an AI way
  let deleteWayId = $state<string | null>(null)
  let deleteWayOpen = $state(false)

  // AI Way form state for the ConfigSheet
  let waySheetOpen = $state(false)
  let editingWayId = $state<string | null>(null)
  let wayForm = $state<Partial<AiWay>>({})

  function openAddWay() {
    editingWayId = null
    wayForm = {
      name: 'New Way',
      kind: 'llm',
      url: form.llmUrl,
      chatModel: form.chatModel,
      embeddingModel: form.embeddingModel
    }
    waySheetOpen = true
  }

  function openEditWay(w: AiWay) {
    editingWayId = w.id
    wayForm = { ...w }
    waySheetOpen = true
  }

  function saveWaySheet() {
    if (editingWayId) {
      const idx = ways.findIndex((w) => w.id === editingWayId)
      if (idx !== -1) ways[idx] = { ...ways[idx], ...wayForm }
    } else {
      const id = uniqueWayId()
      ways = [...ways, { ...wayForm, id } as AiWay]
      if (!defaultWay) defaultWay = id
    }
    waySheetOpen = false
  }

  function confirmRemoveWay(id: string) {
    waySheetOpen = false // Close the edit sheet if open
    deleteWayId = id
    deleteWayOpen = true
  }

  function executeRemoveWay() {
    if (!deleteWayId) return
    const id = deleteWayId
    ways = ways.filter((w) => w.id !== id)
    const next: Record<string, string> = {}
    for (const [action, way] of Object.entries(mapping)) if (way !== id) next[action] = way
    mapping = next
    if (defaultWay === id) defaultWay = ways[0]?.id ?? ''

    deleteWayId = null
    deleteWayOpen = false
  }

  // Unsaved-changes awareness: a snapshot of the last saved/loaded state is
  // compared against the live form, so the save affordances can react.
  let savedSnapshot = $state('')
  function snapshot(): string {
    return JSON.stringify({ form, ways, defaultWay, mapping, actions, cloudKey })
  }
  let dirty = $derived(snapshot() !== savedSnapshot)

  function metaOf(s: Settings): OcrMeta {
    return {
      plainOcrReady: s.plainOcrReady,
      plainOcrNote: s.plainOcrNote,
      cloudOcrReady: s.cloudOcrReady,
      hasOcrCloudKey: s.hasOcrCloudKey
    }
  }

  let toolOptions = $derived(agentTools.map((t) => ({ value: t.id, label: t.label, hint: t.hint })))
  // The tool selected while editing an agent way, so the sheet can show which
  // CLI it runs and, when that CLI is missing, the official install page.
  let selectedTool = $derived(agentTools.find((t) => t.id === wayForm.tool))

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
      ways = s.aiWays ?? []
      defaultWay = s.defaultWay ?? ''
      mapping = { ...(s.aiMapping ?? {}) }
      actions = { ...(s.aiActions ?? {}) }
      agentTools = s.agentTools ?? []
      cloudKey = ''
      app.settings = { llmUrl: form.llmUrl, embeddingModel: form.embeddingModel, chatModel: form.chatModel }
      savedSnapshot = snapshot()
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
      const s = await api.saveSettings({
        ...form,
        ocrCloudKey: cloudKey,
        aiWays: ways,
        defaultWay,
        aiMapping: mapping,
        aiActions: actions
      })
      meta = metaOf(s)
      ways = s.aiWays ?? ways
      defaultWay = s.defaultWay ?? ''
      mapping = { ...(s.aiMapping ?? {}) }
      actions = { ...(s.aiActions ?? {}) }
      cloudKey = ''
      app.settings = { llmUrl: form.llmUrl, embeddingModel: form.embeddingModel, chatModel: form.chatModel }
      savedSnapshot = snapshot()
      app.toast('Settings saved', 'success')
    } catch (e) {
      app.toast((e as Error).message, 'error')
    } finally {
      saving = false
    }
  }

  // Jump to a section without touching the URL, so the History-API router is
  // unaffected; `scroll-mt-24` on each section keeps it clear of the header.
  function jump(id: string) {
    if (typeof document === 'undefined') return
    document.getElementById(id)?.scrollIntoView({ behavior: 'smooth', block: 'start' })
  }

  // ---- AI ways ----

  function uniqueWayId(): string {
    let n = ways.length + 1
    let id = `way-${n}`
    while (ways.some((w) => w.id === id)) id = `way-${++n}`
    return id
  }

  function setMapping(action: string, id: string) {
    const next = { ...mapping }
    if (id) next[action] = id
    else delete next[action]
    mapping = next
  }

  // setAction merges a partial change into one action's setting, replacing the
  // record so Svelte's reactivity picks it up.
  function setAction(action: string, patch: Partial<AiActionSetting>) {
    actions = { ...actions, [action]: { ...actions[action], ...patch } }
  }

  // effortFor resolves an action's shown effort to an offered value, mirroring
  // the server's fallback so the segmented control always shows a selection.
  function effortFor(action: string): string {
    const e = actions[action]?.effort
    return e === 'low' || e === 'medium' || e === 'high' ? e : 'medium'
  }

  // setRoles parses the comma-separated role field into a clean list.
  function setRoles(action: string, text: string) {
    setAction(action, {
      roles: text
        .split(',')
        .map((r) => r.trim())
        .filter(Boolean)
    })
  }

  // A prompt-idiom or re-write mapping only offers agent ways.
  function optionsFor(agentOnly: boolean): AiWay[] {
    return agentOnly ? ways.filter((w) => w.kind === 'agent') : ways
  }
</script>

<div class="space-y-6 pb-24">
  <header class="flex flex-wrap items-start justify-between gap-4">
    <div class="space-y-1">
      <div class="flex items-center gap-2">
        <h1 class="text-2xl font-semibold">Settings</h1>
        <InfoTooltip text="Local configuration. Nothing here leaves this machine." />
      </div>
      <p class="max-w-2xl text-sm text-slate-400">
        Configure the AI ways Context Forge runs with, plus its models, automation and OCR. Everything here is stored on
        this machine.
      </p>
    </div>
  </header>

  {#if loading}
    <div class="card p-6 text-slate-400">Loading…</div>
  {:else}
    <div class="grid gap-8 lg:grid-cols-[12rem_minmax(0,1fr)]">
      <!-- In-page section index: a quick jump between the groups below. -->
      <nav class="hidden lg:block" aria-label="Settings sections">
        <ul class="space-y-1 lg:sticky lg:top-24">
          {#each SECTIONS as s (s.id)}
            <li>
              <button
                type="button"
                class="w-full rounded-lg px-3 py-1.5 text-left text-sm text-slate-400 transition-colors hover:bg-[var(--nav-hover)] hover:text-slate-200"
                onclick={() => jump(s.id)}
              >
                {s.label}
              </button>
            </li>
          {/each}
        </ul>
      </nav>

      <div class="min-w-0 space-y-6">
        <!-- AI ways -->
        <section id="ai-ways" class="card scroll-mt-24 p-5 sm:p-6">
          <div class="space-y-1">
            <div class="flex items-center gap-2">
              <h2 class="text-base font-semibold">AI ways</h2>
              <InfoTooltip
                text="Define how Context Forge runs AI work once here. Analyze & Prompt and Re-write to each map to a way, so those pages show what they run with instead of asking every time."
              />
            </div>
            <p class="max-w-3xl text-sm text-slate-400">
              A <strong class="font-medium text-slate-200">Local LLM</strong> is any server that speaks the Ollama HTTP
              API (Ollama, llama.cpp, LM Studio, LocalAI). An
              <strong class="font-medium text-slate-200">agent / IDE-CLI</strong> is a tool from the registry (Claude Code,
              Codex, Cursor, …).
            </p>
          </div>

          <ul class="mt-4 grid gap-3 sm:grid-cols-2">
            {#each ways as w (w.id)}
              <li
                class="relative flex flex-col justify-between rounded-xl border border-[var(--border)] bg-[var(--surface-2)] p-4 transition hover:border-brand-500/50"
              >
                <div class="flex items-start justify-between gap-2">
                  <div>
                    <h3 class="font-medium text-slate-200">{w.name}</h3>
                    <p class="text-xs text-slate-400 mt-0.5">
                      {#if w.kind === 'llm'}
                        Local LLM &middot; {w.chatModel || 'default chat'}
                      {:else}
                        Agent &middot; {agentTools.find((t) => t.id === w.tool)?.label || 'unknown tool'}
                      {/if}
                    </p>
                  </div>
                  {#if defaultWay === w.id}
                    <span class="chip chip-success shrink-0">Default</span>
                  {/if}
                </div>
                <div class="mt-4 flex gap-2">
                  <button class="btn btn-ghost text-xs flex-1 bg-[var(--surface)]" onclick={() => openEditWay(w)}>
                    Edit
                  </button>
                  {#if defaultWay !== w.id}
                    <button
                      class="btn btn-ghost text-xs flex-1 bg-[var(--surface)]"
                      onclick={() => (defaultWay = w.id)}
                    >
                      Set Default
                    </button>
                  {/if}
                </div>
              </li>
            {/each}
          </ul>

          <button class="btn btn-ghost mt-3 text-xs" onclick={openAddWay}>+ Add AI way</button>

          <div class="mt-6 space-y-4 border-t border-[var(--border)] pt-6">
            <span class="text-xs font-semibold uppercase tracking-wide text-slate-400">Map actions to ways</span>
            <div class="grid gap-3 sm:grid-cols-2 xl:grid-cols-3">
              {#each ACTIONS as a (a.id)}
                <div
                  class="flex flex-col gap-3 rounded-xl border border-[var(--border)] bg-[var(--surface-2)] p-4 transition hover:border-brand-500/50"
                >
                  <div class="flex items-center justify-between gap-2 text-sm font-medium">
                    <span>{a.label}</span>
                    {#if a.agentOnly}<span class="text-xs font-normal text-slate-500">agent only</span>{/if}
                  </div>
                  <label class="block space-y-1.5">
                    <span class="text-xs font-semibold uppercase tracking-wide text-slate-400">AI way</span>
                    <select
                      class="field bg-[var(--surface)]"
                      value={mapping[a.id] ?? ''}
                      onchange={(e) => setMapping(a.id, e.currentTarget.value)}
                    >
                      <option value="">use the default way</option>
                      {#each optionsFor(a.agentOnly) as w (w.id)}
                        <option value={w.id}>{w.name}</option>
                      {/each}
                    </select>
                  </label>

                  <div class="space-y-1.5">
                    <span class="text-xs font-semibold uppercase tracking-wide text-slate-400">Reasoning effort</span>
                    <div class="seg" role="group" aria-label="{a.label} reasoning effort">
                      {#each EFFORTS as e (e)}
                        <button
                          type="button"
                          aria-pressed={effortFor(a.id) === e}
                          onclick={() => setAction(a.id, { effort: e })}
                        >
                          {e}
                        </button>
                      {/each}
                    </div>
                  </div>

                  {#if a.id === 'analyze'}
                    <div class="space-y-3 rounded-lg border border-[var(--border)] bg-[var(--surface)] p-3">
                      <label class="flex cursor-pointer items-center gap-3">
                        <input
                          type="checkbox"
                          class="h-4 w-4"
                          checked={!!actions[a.id]?.rag}
                          onchange={(e) => setAction(a.id, { rag: e.currentTarget.checked })}
                        />
                        <span class="text-sm font-medium">Augment with knowledge base (RAG)</span>
                      </label>
                      {#if actions[a.id]?.rag}
                        <label class="block space-y-1.5">
                          <span class="text-xs font-semibold uppercase tracking-wide text-slate-400">
                            Retrieval query
                          </span>
                          <input
                            class="field bg-[var(--surface-2)]"
                            value={actions[a.id]?.query ?? ''}
                            oninput={(e) => setAction(a.id, { query: e.currentTarget.value })}
                            placeholder="Defaults to the prompt"
                          />
                        </label>
                        <label class="block space-y-1.5">
                          <span class="text-xs font-semibold uppercase tracking-wide text-slate-400">Roles</span>
                          <input
                            class="field bg-[var(--surface-2)]"
                            value={(actions[a.id]?.roles ?? []).join(', ')}
                            oninput={(e) => setRoles(a.id, e.currentTarget.value)}
                            placeholder="e.g. admin (comma-separated)"
                          />
                        </label>
                        <p class="text-xs text-slate-500">
                          Uses the <strong>Default embedding model</strong> below. Empty roles mean the whole knowledge base.
                        </p>
                      {/if}
                    </div>
                  {/if}
                </div>
              {/each}
            </div>
            <p class="text-xs text-slate-500">
              Each action runs with its own reasoning effort; only <strong>analyze</strong> can augment its prompt with the
              knowledge base. Questions and Skills take no AI way — you answer the questions and edit the skills in your tool's
              own folder.
            </p>
          </div>
        </section>

        <!-- AI models -->
        <section id="models" class="card scroll-mt-24 p-5 sm:p-6">
          <div class="space-y-1">
            <h2 class="text-base font-semibold">AI models</h2>
            <p class="max-w-3xl text-sm text-slate-400">
              The local LLM and the models Context Forge uses for chat and for knowledge embeddings.
            </p>
          </div>
          <div class="mt-4 grid gap-4 lg:grid-cols-2">
            <label class="block space-y-1.5 lg:col-span-2">
              <span class="text-xs font-semibold uppercase tracking-wide text-slate-400">Local LLM URL</span>
              <input class="field" bind:value={form.llmUrl} placeholder="http://localhost:11434" />
              <span class="text-xs text-slate-400">
                Any server that speaks the Ollama HTTP API works — Ollama, llama.cpp, LM Studio, LocalAI and others.
              </span>
            </label>
            <label class="block space-y-1.5">
              <span class="text-xs font-semibold uppercase tracking-wide text-slate-400">Default embedding model</span>
              <input class="field" bind:value={form.embeddingModel} placeholder="nomic-embed-text" />
            </label>
            <label class="block space-y-1.5">
              <span class="text-xs font-semibold uppercase tracking-wide text-slate-400">Default chat model</span>
              <input class="field" bind:value={form.chatModel} placeholder="llama3.1" />
              <span class="text-xs text-slate-400">Queued answers are submitted to this model.</span>
            </label>
          </div>
        </section>

        <!-- Automation -->
        <section id="automation" class="card scroll-mt-24 p-5 sm:p-6">
          <div class="space-y-1">
            <div class="flex items-center gap-2">
              <h2 class="text-base font-semibold">Automation (n8n)</h2>
              <InfoTooltip
                text="The n8n base URL every integration on the Integrations page runs against. ctxforge generates the per-service workflow id for you and stores no n8n credentials."
              />
            </div>
            <p class="max-w-3xl text-sm text-slate-400">
              Where your own n8n runs. Integrations point here; no secrets live in ctxforge.
            </p>
          </div>
          <label class="mt-4 block max-w-2xl space-y-1.5">
            <span class="text-xs font-semibold uppercase tracking-wide text-slate-400">n8n base URL</span>
            <input class="field" bind:value={form.n8nUrl} placeholder="http://localhost:5678" />
          </label>
        </section>

        <!-- Image OCR -->
        <section id="ocr" class="card scroll-mt-24 p-5 sm:p-6">
          <div class="space-y-1">
            <div class="flex items-center gap-2">
              <h2 class="text-base font-semibold">Image OCR</h2>
              <InfoTooltip text="How uploaded images are turned into searchable text." />
            </div>
            <p class="max-w-3xl text-sm text-slate-400">Choose how uploaded images are turned into searchable text.</p>
          </div>

          <div class="mt-4 grid gap-3 sm:grid-cols-3">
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
              <p class="mt-1 text-xs text-slate-400">
                Your local LLM's vision model. Describes layout/UI, not just text.
              </p>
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
            <p class="mt-4 rounded-lg border callout-warn p-3 text-xs text-slate-300">
              {meta.plainOcrNote ||
                'Image-to-text only. Good for reading literal text, but it cannot explain how a UI looks. Use a vision model for that.'}
            </p>
          {/if}

          {#if form.ocrEngine === 'vision'}
            <label class="mt-4 block max-w-md space-y-1.5">
              <span class="text-xs font-semibold uppercase tracking-wide text-slate-400">Vision model</span>
              <input class="field" bind:value={form.ocrModel} placeholder="llava" />
            </label>
          {/if}

          {#if form.ocrEngine === 'cloud'}
            <p class="mt-4 rounded-lg border callout-warn p-3 text-xs text-slate-300">
              The image is sent to the service below, which you configure and pay for. Context Forge sends it nowhere
              else. Any OpenAI-compatible chat-completions endpoint works (OpenAI, Azure OpenAI, OpenRouter, …).
            </p>
            <div class="mt-3 grid gap-4 lg:grid-cols-3">
              <label class="block space-y-1.5">
                <span class="text-xs font-semibold uppercase tracking-wide text-slate-400">Service base URL</span>
                <input class="field" bind:value={form.ocrCloudUrl} placeholder="https://api.openai.com/v1" />
              </label>
              <label class="block space-y-1.5">
                <span class="text-xs font-semibold uppercase tracking-wide text-slate-400">
                  API key {meta.hasOcrCloudKey ? '(stored — leave blank to keep)' : ''}
                </span>
                <input class="field" type="password" bind:value={cloudKey} placeholder="••••••••" />
              </label>
              <label class="block space-y-1.5">
                <span class="text-xs font-semibold uppercase tracking-wide text-slate-400">Vision model</span>
                <input class="field" bind:value={form.ocrCloudModel} placeholder="gpt-4o-mini" />
              </label>
            </div>
          {/if}
        </section>

        <!-- Server -->
        <section id="server" class="card scroll-mt-24 space-y-2 p-5 text-sm text-slate-400 sm:p-6">
          <h2 class="text-base font-semibold text-slate-200">Server</h2>
          <p>Binding: {app.local ? 'localhost only' : app.host}</p>
          <p>Session: {app.needsPin ? 'PIN protected' : 'open on localhost'}</p>
          <p class="max-w-3xl text-xs text-slate-500">
            Start with <code>ctxforge serve</code>. To expose on the network, pass <code>--host 0.0.0.0</code>: the UI
            PIN is prompted at startup (or set <code>CTXFORGE_PIN</code> in <code>ctxforge.env</code>), and machine
            clients need
            <code>--key</code>.
          </p>
        </section>
      </div>
    </div>
  {/if}
</div>

{#if !loading && dirty}
  <div
    class="fixed top-0 right-0 bottom-0 z-50 flex w-80 flex-col border-l border-[var(--border)] bg-[var(--surface)] p-6 shadow-2xl animate-in slide-in-from-right-full duration-300"
  >
    <div class="mb-2 text-lg font-semibold">Unsaved changes</div>
    <p class="text-sm text-slate-400">You have modified your settings. Save your changes to apply them.</p>
    <div class="mt-auto flex flex-col gap-3">
      <button class="btn btn-primary w-full py-2.5" onclick={save} disabled={saving}>
        {saving ? 'Saving…' : 'Save changes'}
      </button>
      <button class="btn btn-ghost w-full py-2.5 text-danger" onclick={load} disabled={saving}>Discard</button>
    </div>
  </div>
{/if}

<ConfigSheet bind:open={waySheetOpen} title={editingWayId ? 'Edit AI Way' : 'Add AI Way'}>
  <div class="space-y-4 py-2">
    <label class="block space-y-1.5">
      <span class="text-xs font-semibold uppercase tracking-wide text-slate-400">
        Name <span class="text-danger">*</span>
      </span>
      <input class="field" bind:value={wayForm.name} placeholder="e.g. Local LLM" />
    </label>
    <label class="block space-y-1.5">
      <span class="text-xs font-semibold uppercase tracking-wide text-slate-400">Type</span>
      <select class="field" bind:value={wayForm.kind}>
        <option value="llm">Local LLM</option>
        <option value="agent">Agent / IDE-CLI</option>
      </select>
    </label>

    {#if wayForm.kind === 'llm'}
      <label class="block space-y-1.5">
        <span class="text-xs font-semibold uppercase tracking-wide text-slate-400">Local LLM URL</span>
        <input class="field" bind:value={wayForm.url} placeholder="http://localhost:11434" />
      </label>
      <div class="grid gap-3 sm:grid-cols-2">
        <label class="block space-y-1.5">
          <span class="text-xs font-semibold uppercase tracking-wide text-slate-400">Chat model</span>
          <input class="field" bind:value={wayForm.chatModel} placeholder="llama3.1" />
        </label>
        <label class="block space-y-1.5">
          <span class="text-xs font-semibold uppercase tracking-wide text-slate-400">Embedding model</span>
          <input class="field" bind:value={wayForm.embeddingModel} placeholder="nomic-embed-text" />
        </label>
      </div>
    {:else}
      <div class="space-y-1.5">
        <span class="text-xs font-semibold uppercase tracking-wide text-slate-400">AI Tool</span>
        <SearchSelect
          label="AI tool"
          options={toolOptions}
          value={wayForm.tool ?? ''}
          onchange={(id: string) => (wayForm.tool = id)}
          placeholder="Choose a tool…"
        />
        {#if selectedTool}
          <p class="pt-1 text-xs leading-relaxed text-slate-500">
            {#if selectedTool.cli}
              Runs the <code class="rounded bg-[var(--surface-2)] px-1 py-0.5 text-slate-400">{selectedTool.cli}</code>
              CLI.
            {:else}
              No CLI — this runs inside {selectedTool.label}'s own chat.
            {/if}
            {#if selectedTool.install}
              <a
                class="ml-1 text-brand-400 hover:underline"
                href={selectedTool.install}
                target="_blank"
                rel="noreferrer"
              >
                Install ↗
              </a>
            {/if}
          </p>
        {/if}
      </div>
    {/if}
  </div>

  {#snippet footer()}
    {#if editingWayId}
      <button class="btn btn-danger" onclick={() => confirmRemoveWay(editingWayId!)}>
        <Trash2 class="size-4" />
      </button>
    {/if}
    <span class="flex-1"></span>
    <button class="btn btn-ghost" onclick={() => (waySheetOpen = false)}>Cancel</button>
    <button class="btn btn-primary" onclick={saveWaySheet} disabled={!wayForm.name?.trim()}>Done</button>
  {/snippet}
</ConfigSheet>

<ConfigSheet
  bind:open={deleteWayOpen}
  title="Remove AI Way"
  description="Are you sure you want to remove this AI Way? This action cannot be undone."
>
  {#snippet icon()}<Trash2 class="size-4" />{/snippet}

  <div class="text-sm text-slate-400">
    <p>If this way is mapped to any actions, those actions will fall back to the default way.</p>
  </div>

  {#snippet footer()}
    <button class="btn btn-ghost flex-1" onclick={() => (deleteWayOpen = false)}>Cancel</button>
    <button class="btn btn-danger flex-1" onclick={executeRemoveWay}>Remove</button>
  {/snippet}
</ConfigSheet>
