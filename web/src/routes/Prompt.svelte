<script lang="ts">
  // Analyze & Prompt. One surface that both builds the reverse-engineering
  // prompt for the tool the user actually uses and runs the investigation. The
  // assistant turn is the resolved prompt (copy it, submit it, or queue it for
  // the configured AI); running it streams the model's output live below. Every
  // knob — the engine, model, effort, RAG and the tool-adapted template — lives
  // in a sliding sheet so the surface stays as quiet as a chat box.
  import { api } from '../lib/api'
  import { app } from '../lib/app.svelte'
  import { router, navigate } from '../lib/router.svelte'
  import { SvelteURLSearchParams } from 'svelte/reactivity'
  import SearchSelect from '../lib/components/SearchSelect.svelte'
  import * as Tabs from '$lib/components/ui/tabs'
  import InfoTooltip from '../components/InfoTooltip.svelte'
  import ChatThread from '../components/chat/ChatThread.svelte'
  import ChatComposer from '../components/chat/ChatComposer.svelte'
  import ConfigSheet from '../components/ConfigSheet.svelte'
  import { nextId, type ChatMessage } from '../components/chat/types'
  import SlidersHorizontal from '@lucide/svelte/icons/sliders-horizontal'
  import Copy from '@lucide/svelte/icons/copy'
  import Clock from '@lucide/svelte/icons/clock'
  import RotateCcw from '@lucide/svelte/icons/rotate-ccw'
  import Play from '@lucide/svelte/icons/play'
  import type { Event, Models, PromptBrief, PromptFeature, PromptTool, PromptView } from '../lib/types'

  let tools = $state<PromptTool[]>([])
  let tool = $state('')
  let label = $state('')
  let cli = $state('')
  let template = $state('')
  let features = $state<PromptFeature[]>([])
  let briefs = $state<PromptBrief[]>([])
  let enabled = $state<Record<string, boolean>>({})
  let history = $state<Event[]>([])
  let loading = $state(true)
  let saving = $state(false)
  let running = $state(false)
  let sheetOpen = $state(false)
  let historyOpen = $state(false)
  let draft = $state('')

  let vars = $state({ project: '', purpose: '', scope: '', extra: '' })

  // The thread. The live assistant turn — tracked by id so a run's output is
  // never clobbered — always shows the current resolved prompt. Sending folds
  // extra instructions in and appends a fresh turn so the prompt's evolution
  // stays readable.
  let messages = $state<ChatMessage[]>([])
  let promptTurnId = $state('')

  // The chosen tool lives in the URL (?tool=) so the studio is linkable and
  // survives a hard refresh; the engine shares the query (?engine=).
  let requestedTool = $derived(new SvelteURLSearchParams(router.search).get('tool') ?? '')

  const ENGINES = ['agent', 'llm']
  let engine = $derived.by(() => {
    const e = new SvelteURLSearchParams(router.search).get('engine') ?? 'agent'
    return ENGINES.includes(e) ? e : 'agent'
  })
  let engineLabel = $derived(engine === 'agent' ? 'Agent CLI' : 'Local LLM')

  // The analyze half's settings. A local model is the default provider; Agent
  // CLI is the default engine because the skill is what does the work.
  let models = $state<Pick<Models, 'embedding' | 'chat'>>({ embedding: [], chat: [] })
  let loadingModels = $state(true)
  let chatModel = $state('')
  let embeddingModel = $state('')
  let effort = $state('medium')
  let useRag = $state(true)
  let ragQuery = $state('')
  let ragRoles = $state('')

  const SYSTEM_HINT =
    'Describe your project or add instructions — the prompt is rewritten in your tool’s idiom. Copy it, submit it, or run it live.'

  // applyTool swaps the studio to a tool's idiom: its template, its selectable
  // pre-texts and the capabilities it actually documents. Unsupported features
  // are shown but cannot be switched on, so the prompt never claims tooling the
  // tool lacks.
  function applyTool(p: PromptView) {
    tool = p.tool
    label = p.label
    cli = p.cli
    template = p.template
    features = p.features ?? []
    briefs = p.briefs ?? []
    const next: Record<string, boolean> = {}
    for (const f of features) if (f.supported) next[f.id] = true
    enabled = next
    // Seed the focus from the full brief on first load; a custom focus the user
    // typed is never overwritten by a later tool switch.
    if (!vars.scope && briefs.length) vars.scope = briefs[0].text
    seedThread()
  }

  // A fresh thread for the current tool: one assistant turn carrying the
  // resolved prompt. No masthead — the tool is shown by the selector itself.
  function seedThread() {
    const id = nextId('a')
    promptTurnId = id
    messages = [{ id, role: 'assistant', text: resolved, markdown: false }]
  }

  async function load() {
    loading = true
    try {
      const p = await api.prompt(requestedTool || undefined)
      tools = p.tools ?? []
      applyTool(p)
      const facts = await api.facts().catch(() => null)
      if (facts) {
        vars.project = facts.root ?? ''
        vars.purpose = facts.purpose?.kind ?? ''
      }
      await loadHistory()
    } catch (e) {
      app.toast((e as Error).message, 'error')
    } finally {
      loading = false
    }
  }
  void load()

  async function loadModels() {
    loadingModels = true
    try {
      models = await api.models()
      chatModel = models.chat[0] ?? ''
      embeddingModel = models.embedding[0] ?? ''
    } catch (e) {
      app.toast((e as Error).message, 'error')
    } finally {
      loadingModels = false
    }
  }
  void loadModels()

  // Re-apply whenever the tool in the URL changes (including back/forward).
  $effect(() => {
    const id = requestedTool
    if (id === tool) return
    void applyToolById(id)
  })

  async function applyToolById(id: string) {
    try {
      applyTool(await api.prompt(id || undefined))
    } catch (e) {
      app.toast((e as Error).message, 'error')
    }
  }

  let toolOptions = $derived(tools.map((t) => ({ value: t.id, label: t.label, hint: t.hint })))

  // The pre-text the user picked is the one whose text matches the focus field,
  // so editing the focus by hand reads as a custom (unselected) brief.
  let briefId = $derived(briefs.find((b) => b.text === vars.scope)?.id ?? '')
  let briefOptions = $derived(briefs.map((b) => ({ value: b.id, label: b.label, hint: b.text })))

  function setTool(id: string) {
    const p = new SvelteURLSearchParams(router.search)
    if (id) p.set('tool', id)
    else p.delete('tool')
    const qs = p.toString()
    navigate('/prompt' + (qs ? `?${qs}` : ''))
  }

  function setBrief(id: string) {
    const b = briefs.find((x) => x.id === id)
    if (b) vars.scope = b.text
  }

  function setEngine(value: string) {
    const p = new SvelteURLSearchParams(router.search)
    if (value === 'agent') p.delete('engine')
    else p.set('engine', value)
    const qs = p.toString()
    navigate('/prompt' + (qs ? `?${qs}` : ''))
  }

  // The {{tools}} block is built from the features the user kept switched on
  // for this tool, rendered in the tool's own voice.
  let featureBlock = $derived(
    features
      .filter((f) => f.supported && enabled[f.id])
      .map((f) => f.snippet)
      .filter(Boolean)
      .join('\n')
  )

  let resolved = $derived(
    template
      .replaceAll('{{tools}}', featureBlock || '(no optional tooling features selected)')
      .replaceAll('{{project}}', vars.project || '(this project)')
      .replaceAll('{{purpose}}', vars.purpose || 'unknown')
      .replaceAll('{{scope}}', vars.scope || 'the whole repository')
      .replaceAll('{{extra}}', vars.extra || '')
  )

  let activeCount = $derived(features.filter((f) => f.supported && enabled[f.id]).length)

  // Keep the prompt turn in step with the resolved prompt as the focus,
  // features and template change.
  $effect(() => {
    const r = resolved
    const turn = messages.find((m) => m.id === promptTurnId)
    if (turn) turn.text = r
  })

  // Sending folds the text into {{extra}} and appends a user turn plus a fresh
  // assistant turn carrying the recomputed prompt.
  function send(text: string) {
    messages.push({ id: nextId('u'), role: 'user', text })
    vars.extra = vars.extra ? `${vars.extra}\n${text}` : text
    const id = nextId('a')
    promptTurnId = id
    messages.push({ id, role: 'assistant', text: resolved, markdown: false })
  }

  // run streams one analysis of the prompt. Deltas are appended to a live
  // assistant turn as they arrive, so the output paints progressively — the UI
  // never waits for the whole response.
  async function run(text: string) {
    if (running) return
    const brief = text.trim()
    if (!brief) return
    running = true

    messages.push({ id: nextId('u'), role: 'user', text: brief })
    const liveId = nextId('a')
    messages.push({
      id: liveId,
      role: 'assistant',
      text: '',
      meta: `${engineLabel}${chatModel ? ` · ${chatModel}` : ''}`,
      markdown: true,
      pending: true
    })

    const live = () => messages.find((m) => m.id === liveId)
    try {
      const res = await fetch('/api/analyze', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        credentials: 'same-origin',
        body: JSON.stringify({
          engine,
          model: chatModel,
          embeddingModel,
          effort,
          prompt: brief,
          useRag,
          query: ragQuery,
          roles: ragRoles
            .split(',')
            .map((r) => r.trim())
            .filter(Boolean)
        })
      })
      if (!res.ok || !res.body) {
        const t = await res.text()
        throw new Error(t || `Analyze failed (${res.status})`)
      }
      const reader = res.body.getReader()
      const decoder = new TextDecoder()
      let buffer = ''
      for (;;) {
        const { value, done } = await reader.read()
        if (done) break
        buffer += decoder.decode(value, { stream: true })
        const lines = buffer.split('\n')
        buffer = lines.pop() ?? ''
        for (const line of lines) {
          if (!line.trim()) continue
          let evt: { type: string; data: string }
          try {
            evt = JSON.parse(line) as { type: string; data: string }
          } catch {
            continue
          }
          if (evt.type === 'delta') {
            const m = live()
            if (m) m.text += evt.data
          } else if (evt.type === 'log') {
            messages.push({ id: nextId('log'), role: 'activity', text: evt.data })
          } else if (evt.type === 'error') {
            app.toast(evt.data, 'error')
            const m = live()
            if (m) m.text += `\n\n> error: ${evt.data}`
          }
        }
      }
      const m = live()
      if (m) {
        m.pending = false
        if (!m.text.trim()) m.text = '_The analysis finished without any output._'
      }
      app.toast('Analysis finished', 'success')
    } catch (e) {
      const m = live()
      if (m) {
        m.pending = false
        m.text = m.text.trim() ? `${m.text}\n\n> error: ${(e as Error).message}` : `> error: ${(e as Error).message}`
      }
      app.toast((e as Error).message, 'error')
    } finally {
      running = false
    }
  }

  async function copy(text: string) {
    try {
      await navigator.clipboard.writeText(text)
      app.toast('Prompt copied', 'success')
    } catch {
      app.toast('Copy failed — select and copy manually', 'error')
    }
  }

  async function persist(text: string, queue: boolean) {
    saving = true
    try {
      await api.savePrompt({ tool, resolved: text, queue, delaySeconds: 7200 })
      app.toast(
        queue ? 'Queued — sent to the configured AI when the timer ends' : 'Submitted (logged to the audit trail)',
        'success'
      )
      await loadHistory()
    } catch (e) {
      app.toast((e as Error).message, 'error')
    } finally {
      saving = false
    }
  }

  // The template is generated from the tool's own conventions; resetting drops
  // any local edits back to that default. ctxforge stores no template.
  async function resetTemplate() {
    try {
      applyTool(await api.prompt(tool))
      app.toast(`Template reset to the ${label} default`, 'success')
    } catch (e) {
      app.toast((e as Error).message, 'error')
    }
  }

  async function loadHistory() {
    try {
      history = ((await api.promptHistory()) as unknown as { history?: Event[] }).history ?? []
    } catch (e) {
      app.toast((e as Error).message, 'error')
    }
  }

  // A history row is an audit event: its Detail carries the tool and the exact
  // resolved prompt that was submitted. The detail is opaque JSON, so it is
  // parsed defensively rather than trusted.
  interface RecInfo {
    tool?: string
    resolved?: string
  }
  function recInfo(rec: Event): RecInfo {
    try {
      const parsed: unknown = JSON.parse(rec.detail)
      if (parsed && typeof parsed === 'object') return parsed
      return {}
    } catch {
      return {}
    }
  }

  async function copyVersion(rec: Event) {
    const text = recInfo(rec).resolved || ''
    if (!text) return
    await copy(text)
  }

  async function removeVersion(id: string) {
    try {
      await api.deletePromptHistory(id)
      await loadHistory()
    } catch (e) {
      app.toast((e as Error).message, 'error')
    }
  }

  function stamp(iso: string) {
    if (!iso) return ''
    const d = new Date(iso)
    return Number.isNaN(d.getTime()) ? iso : d.toLocaleString()
  }
</script>

<div class="chat-page">
  <header class="mb-1 flex flex-wrap items-center justify-between gap-2">
    <div class="flex items-center gap-2">
      <h1 class="text-xl font-semibold">Analyze &amp; Prompt</h1>
      <InfoTooltip
        text="Build the reverse-engineering prompt for the tool you actually use, then run the investigation from the same page. Pick your tool and a focus, switch on the capabilities it has activated, then copy, submit or run the prompt."
      />
    </div>
    <div class="flex items-center gap-2">
      <button class="chat-tool" onclick={() => (historyOpen = true)}>
        <Clock class="size-3.5" />
        History
        {#if history.length}<span class="text-slate-500">· {history.length}</span>{/if}
      </button>
      <button class="chat-tool" onclick={() => (sheetOpen = true)}>
        <SlidersHorizontal class="size-3.5" />
        Configure
      </button>
    </div>
  </header>

  {#if loading}
    <div class="flex flex-1 items-center justify-center text-slate-400">Loading template…</div>
  {:else}
    <div class="mb-2 flex flex-wrap items-end gap-3">
      <SearchSelect
        label="AI tool"
        options={toolOptions}
        bind:value={tool}
        onchange={setTool}
        placeholder="Choose a tool…"
      />
      <SearchSelect
        label="Analysis focus"
        options={briefOptions}
        value={briefId}
        onchange={setBrief}
        placeholder="Custom focus"
      />
    </div>

    <ChatThread {messages}>
      {#snippet actions(m: ChatMessage)}
        <button class="btn btn-ghost text-xs" onclick={() => copy(m.text)}>
          <Copy class="size-3.5" /> Copy
        </button>
        <button class="btn btn-ghost text-xs" onclick={() => persist(m.text, false)} disabled={saving}>
          Submit now
        </button>
        <button class="btn btn-primary text-xs" onclick={() => persist(m.text, true)} disabled={saving}>
          <Clock class="size-3.5" /> Queue (2h)
        </button>
      {/snippet}
    </ChatThread>

    <ChatComposer
      bind:value={draft}
      placeholder="Add instructions or describe your project…"
      hint={SYSTEM_HINT}
      sendLabel="Add to the prompt"
      onsubmit={send}
    >
      {#snippet leading()}
        <button class="chat-tool" onclick={() => (sheetOpen = true)}>
          <SlidersHorizontal class="size-3.5" />
          Configure
          <span class="text-slate-500">· {activeCount} features</span>
        </button>
        <button class="chat-tool" onclick={() => run(resolved)} disabled={running || loading}>
          <Play class="size-3.5" />
          Run analysis
        </button>
      {/snippet}
    </ChatComposer>
  {/if}
</div>

<!-- Everything that shapes the prompt and the run: the engine and model, the
     RAG knobs, the tool's variables, its switchable features and the template. -->
<ConfigSheet
  bind:open={sheetOpen}
  title="Analyze &amp; prompt configuration"
  description={cli
    ? `Run locally, or paste the prompt into ${label} (launch with \`${cli}\`).`
    : `Run locally, or paste the prompt into ${label}'s chat.`}
>
  {#snippet icon()}<SlidersHorizontal class="size-4" />{/snippet}

  <section>
    <span class="sheet-label">Engine</span>
    <Tabs.Root value={engine} onValueChange={setEngine}>
      <Tabs.List class="w-full">
        <Tabs.Trigger value="agent" class="flex-1 justify-center">Agent CLI</Tabs.Trigger>
        <Tabs.Trigger value="llm" class="flex-1 justify-center">Local LLM</Tabs.Trigger>
      </Tabs.List>
    </Tabs.Root>
  </section>

  <section class="space-y-3">
    <span class="sheet-label">Model</span>
    {#if engine === 'llm'}
      {#if loadingModels}
        <p class="text-sm text-slate-400">Querying the local LLM…</p>
      {:else if models.chat.length === 0}
        <p class="text-sm text-amber-400">No models found. Is the local LLM running? Set its URL in Settings.</p>
      {:else}
        <label class="block">
          <span class="mb-1 block text-xs text-slate-400">Chat model</span>
          <select class="field" bind:value={chatModel}>
            {#each models.chat as m (m)}<option value={m}>{m}</option>{/each}
          </select>
        </label>
        <label class="block">
          <span class="mb-1 block text-xs text-slate-400">Embedding model</span>
          <select class="field" bind:value={embeddingModel}>
            {#each models.embedding as m (m)}<option value={m}>{m}</option>{/each}
          </select>
        </label>
      {/if}
    {:else}
      <label class="block">
        <span class="mb-1 block text-xs text-slate-400">Agent executable</span>
        <input class="field" bind:value={chatModel} placeholder="claude, codex, kiro-cli…" />
      </label>
    {/if}

    <label class="block">
      <span class="mb-1 block text-xs text-slate-400">Reasoning effort</span>
      <select class="field" bind:value={effort}>
        <option value="low">low</option>
        <option value="medium">medium</option>
        <option value="high">high</option>
        <option value="max">max</option>
      </select>
    </label>
  </section>

  <section class="space-y-3">
    <span class="sheet-label">Knowledge base</span>
    <label class="flex items-center gap-2 text-sm">
      <input type="checkbox" bind:checked={useRag} />
      <span>Augment with the knowledge base (RAG)</span>
    </label>
    {#if useRag}
      <input class="field" bind:value={ragQuery} placeholder="Retrieval query (optional)" />
      <input class="field" bind:value={ragRoles} placeholder="roles for retrieval (comma-separated)" />
    {/if}
  </section>

  <section class="space-y-3">
    <span class="sheet-label">Variables</span>
    <label class="block">
      <span class="mb-1 block text-xs text-slate-400">Project</span>
      <input class="field" bind:value={vars.project} placeholder="my-service" />
    </label>
    <label class="block">
      <span class="mb-1 block text-xs text-slate-400">Purpose</span>
      <input class="field" bind:value={vars.purpose} placeholder="web-application" />
    </label>
    <label class="block">
      <span class="mb-1 block text-xs text-slate-400">Focus</span>
      <textarea class="field h-20 resize-none" bind:value={vars.scope} placeholder="the whole repository"></textarea>
    </label>
    <label class="block">
      <span class="mb-1 block text-xs text-slate-400">Extra instructions</span>
      <textarea class="field h-24 resize-none" bind:value={vars.extra} placeholder="Anything specific to emphasize…"
      ></textarea>
    </label>
  </section>

  <section>
    <div class="mb-2 flex items-center justify-between">
      <span class="sheet-label mb-0">Features in the prompt</span>
      <span class="chip">{activeCount} on</span>
    </div>
    <ul class="space-y-2">
      {#each features as f (f.id)}
        <li class="flex items-start gap-3 rounded-xl border border-border p-3">
          <input
            type="checkbox"
            class="mt-1"
            checked={!!enabled[f.id]}
            disabled={!f.supported}
            onchange={(e) => (enabled = { ...enabled, [f.id]: e.currentTarget.checked })}
          />
          <div class="min-w-0 flex-1">
            <div class="flex flex-wrap items-center gap-2">
              <span class="text-sm font-medium">{f.label}</span>
              {#if !f.supported}<span class="chip">unavailable</span>{/if}
            </div>
            <p class="text-xs text-slate-400">{f.detail || 'No documented capability for this tool.'}</p>
          </div>
        </li>
      {/each}
    </ul>
  </section>

  <section>
    <div class="mb-2 flex items-center justify-between">
      <span class="sheet-label mb-0">Template · {label}</span>
      <button class="btn btn-ghost text-xs" onclick={resetTemplate} disabled={saving}>
        <RotateCcw class="size-3.5" /> Reset
      </button>
    </div>
    <InfoTooltip
      class="mb-2"
      text={'Placeholders: {{tools}} (switched-on features), {{project}}, {{purpose}}, {{scope}}, {{extra}}.'}
    />
    <textarea class="field h-52 resize-y font-mono text-xs" bind:value={template} spellcheck="false"></textarea>
  </section>

  {#snippet footer()}
    <button class="btn btn-ghost w-full justify-center" onclick={() => (sheetOpen = false)}>Done</button>
  {/snippet}
</ConfigSheet>

<!-- The audited submission history, opened from the header History button. -->
<ConfigSheet
  bind:open={historyOpen}
  title="Prompt history"
  description="Every submission is an audited process — this history is the audit log."
>
  {#snippet icon()}<Clock class="size-4" />{/snippet}
  {#if history.length === 0}
    <p class="text-sm text-slate-400">No prompts submitted yet.</p>
  {:else}
    <ul class="space-y-2">
      {#each history as rec (rec.id)}
        <li class="rounded-xl border border-border p-3">
          <div class="flex flex-wrap items-center gap-2">
            <span class="chip">{rec.subject || recInfo(rec).tool || 'prompt'}</span>
            <span
              class={rec.status === 'queued'
                ? 'chip chip-warn'
                : rec.status === 'error'
                  ? 'chip !border-rose-400/40 !bg-rose-400/10 !text-rose-500'
                  : 'chip chip-success'}
            >
              {rec.status}
            </span>
            <span class="text-xs text-slate-400">{stamp(rec.created_at)}</span>
          </div>
          <p class="mt-1 line-clamp-2 text-xs text-slate-400">{recInfo(rec).resolved}</p>
          <div class="mt-2 flex gap-2">
            <button class="btn btn-ghost text-xs" onclick={() => copyVersion(rec)}>Copy</button>
            <button class="btn btn-danger text-xs" onclick={() => removeVersion(rec.id)}>Delete</button>
          </div>
        </li>
      {/each}
    </ul>
  {/if}
</ConfigSheet>
