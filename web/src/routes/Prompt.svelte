<script lang="ts">
  // Analyze & Prompt. One surface that both builds the reverse-engineering
  // prompt for the tool the user actually uses and runs the investigation. The
  // generated prompt fills an editable box; picking an analysis focus rewrites
  // it; the send icon runs it now and the analysis streams above. Which AI way
  // the run and the prompt idiom use is configured once in Settings, so the
  // surface shows the way it will run with instead of asking every time. The
  // remaining knobs — effort, RAG, variables, features and template — live in a
  // sliding sheet so the surface stays as quiet as a chat box.
  import { api } from '../lib/api'
  import { app } from '../lib/app.svelte'
  import SearchSelect from '../lib/components/SearchSelect.svelte'
  import InfoTooltip from '../components/InfoTooltip.svelte'
  import ChatThread from '../components/chat/ChatThread.svelte'
  import ConfigSheet from '../components/ConfigSheet.svelte'
  import Link from '../components/Link.svelte'
  import { nextId, type ChatMessage } from '../components/chat/types'
  import SlidersHorizontal from '@lucide/svelte/icons/sliders-horizontal'
  import Clock from '@lucide/svelte/icons/clock'
  import RotateCcw from '@lucide/svelte/icons/rotate-ccw'
  import Send from '@lucide/svelte/icons/send'
  import LoaderCircle from '@lucide/svelte/icons/loader-circle'
  import Trash2 from '@lucide/svelte/icons/trash-2'
  import type { AiWay, Event, PromptBrief, PromptFeature, PromptTool, PromptView } from '../lib/types'

  let tool = $state('')
  let label = $state('')
  let template = $state('')
  let features = $state<PromptFeature[]>([])
  let briefs = $state<PromptBrief[]>([])
  let enabled = $state<Record<string, boolean>>({})
  let history = $state<Event[]>([])
  let loading = $state(true)
  let running = $state(false)
  let sheetOpen = $state(false)
  let historyOpen = $state(false)

  // History deletion confirmation
  let deleteHistoryId = $state<string | null>(null)
  let deleteHistoryOpen = $state(false)

  function confirmRemoveVersion(id: string) {
    deleteHistoryId = id
    deleteHistoryOpen = true
  }

  async function executeRemoveVersion() {
    if (!deleteHistoryId) return
    try {
      await api.deletePromptHistory(deleteHistoryId)
      await loadHistory()
    } catch (e) {
      app.toast((e as Error).message, 'error')
    } finally {
      deleteHistoryId = null
      deleteHistoryOpen = false
    }
  }

  let vars = $state({ project: '', purpose: '', scope: '', extra: '' })

  // The output thread holds only the streaming analysis — no prompt echo and no
  // per-turn actions. The prompt lives in the box beside the send icon.
  let messages = $state<ChatMessage[]>([])

  // The AI ways are configured once in Settings. The run maps to the "analyze"
  // way (its engine and model) and the prompt idiom maps to the "prompt" way
  // (its tool), so this page never re-asks which AI to use — it shows the way
  // it runs with and links to Settings to change it.
  let ways = $state<AiWay[]>([])
  let defaultWay = $state('')
  let mapping = $state<Record<string, string>>({})

  // pickWay mirrors the server's resolution: the action's mapping, else the
  // default way. A pure function so load() can resolve the freshly fetched
  // settings before the derived values recompute.
  function pickWay(ws: AiWay[], map: Record<string, string>, def: string, action: string): AiWay | undefined {
    const id = map[action] || def
    return ws.find((w) => w.id === id)
  }

  let analyzeWay = $derived(pickWay(ways, mapping, defaultWay, 'analyze'))

  // "analyze" runs on any way: an agent way runs its CLI, a Local LLM way runs
  // its chat model. The prompt idiom needs an agent, so a Local LLM way names
  // no tool and the server falls back to its documented default.
  let engine = $derived(analyzeWay?.kind === 'llm' ? 'llm' : 'agent')
  let runModel = $derived.by(() => {
    if (!analyzeWay) return ''
    return analyzeWay.kind === 'llm' ? (analyzeWay.chatModel ?? '') : (analyzeWay.tool ?? '')
  })
  let runEmbedding = $derived(analyzeWay?.kind === 'llm' ? (analyzeWay.embeddingModel ?? '') : '')
  let wayName = $derived(analyzeWay?.name ?? (engine === 'llm' ? 'Local LLM' : 'IDE/CLI'))

  let supportsRun = $derived.by(() => {
    if (engine === 'llm') return true
    const t = agentTools.find(x => x.id === runModel)
    return !!t?.cli
  })

  // The reasoning effort is configured once in Settings and read at load; the
  // run sends it so an agent CLI that documents an effort flag honors it.
  let effort = $state('medium')
  let useRag = $state(true)
  let ragQuery = $state('')
  let ragRoles = $state('')

  let agentTools = $state<PromptTool[]>([])

  // applyTool swaps the studio to a tool's idiom: its template, its selectable
  // pre-texts and the capabilities it actually documents. Unsupported features
  // are shown but cannot be switched on, so the prompt never claims tooling the
  // tool lacks.
  function applyTool(p: PromptView) {
    tool = p.tool
    label = p.label
    template = p.template
    features = p.features ?? []
    briefs = p.briefs ?? []
    agentTools = p.tools ?? []
    const next: Record<string, boolean> = {}
    for (const f of features) if (f.supported) next[f.id] = true
    enabled = next
    // Seed the focus from the full brief on first load; a custom focus the user
    // typed is never overwritten by a later tool switch.
    if (!vars.scope && briefs.length) vars.scope = briefs[0].text
  }

  async function load() {
    loading = true
    try {
      const s = await api.settings()
      ways = s.aiWays ?? []
      defaultWay = s.defaultWay ?? ''
      mapping = { ...(s.aiMapping ?? {}) }
      // The reasoning effort is configured once in Settings; the run uses it.
      effort = s.reasoningEffort || 'medium'
      const idiom = pickWay(ways, mapping, defaultWay, 'prompt')
      await applyToolById(idiom?.kind === 'agent' ? (idiom.tool ?? '') : '')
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

  // Re-apply the prompt idiom for the mapped tool, which the server resolves
  // into that tool's template, its selectable pre-texts and its capabilities.
  async function applyToolById(id: string) {
    try {
      applyTool(await api.prompt(id || undefined))
    } catch (e) {
      app.toast((e as Error).message, 'error')
    }
  }

  // The pre-text the user picked is the one whose text matches the focus field,
  // so editing the focus by hand reads as a custom (unselected) brief.
  let briefId = $derived(briefs.find((b) => b.text === vars.scope)?.id ?? '')
  let briefOptions = $derived(briefs.map((b) => ({ value: b.id, label: b.label, hint: b.text })))

  function setBrief(id: string) {
    const b = briefs.find((x) => x.id === id)
    if (b) vars.scope = b.text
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

  // The prompt is editable and derived: it refills from the generated template
  // whenever the tool, focus, features or template change, so selecting an
  // analysis focus updates the prompt. A hand edit overrides it until the next
  // such change.
  let promptText = $derived(resolved)

  // run streams one analysis of the prompt. Deltas are appended to a live
  // assistant turn as they arrive, so the output paints progressively — the UI
  // never waits for the whole response. Sending the prompt is the send-now
  // action; there is no separate queue.
  async function run(text: string) {
    if (running) return
    const brief = text.trim()
    if (!brief) return
    running = true

    const liveId = nextId('a')
    messages.push({
      id: liveId,
      role: 'assistant',
      text: '',
      meta: runModel ? `${wayName} · ${runModel}` : wayName,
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
          model: runModel,
          embeddingModel: runEmbedding,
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
    confirmRemoveVersion(id)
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
        text="Build the reverse-engineering prompt for the tool you use, edit it, then send it to run the investigation. Pick a focus to fill the prompt; the AI way the run and the prompt use is configured once in Settings."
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
        {#if label}<span class="text-slate-500">· {label}</span>{/if}
      </button>
    </div>
  </header>

  {#if loading}
    <div class="flex flex-1 items-center justify-center text-slate-400">Loading template…</div>
  {:else}
    <div class="mb-2 flex flex-wrap items-end gap-3">
      <SearchSelect
        label="Analysis focus"
        options={briefOptions}
        value={briefId}
        onchange={setBrief}
        placeholder="Custom focus"
      />
    </div>

    <ChatThread {messages}>
      {#snippet empty()}
        <div class="chat-empty">
          {#if supportsRun}
            <p>The prompt below is ready. Send it to run the analysis, or edit it first.</p>
          {:else}
            <p>The prompt below is ready.</p>
            <p class="text-amber-500 mt-2">
              <strong>{label}</strong> does not support background CLI execution. Copy the prompt and paste it directly into your IDE.
            </p>
          {/if}
        </div>
      {/snippet}
    </ChatThread>

    <div class="chat-composer">
      <div class="chat-composer-box">
        <textarea
          class="chat-input"
          bind:value={promptText}
          spellcheck="false"
          aria-label="Analysis prompt"
          placeholder="Describe the investigation you want…"></textarea>
        <div class="chat-composer-bar">
          <Link
            href="/settings"
            class="text-xs text-slate-500 underline-offset-2 hover:text-slate-300 hover:underline"
            title="Change the AI way and reasoning effort in Settings"
          >
            Runs with <strong class="font-medium text-slate-400">{wayName}</strong>{#if engine === 'agent'}<span>
                · {effort} effort
              </span>{/if}
          </Link>
          {#if supportsRun}
            <button
              type="button"
              class="chat-send"
              onclick={() => run(promptText)}
              disabled={running || !promptText.trim()}
              aria-label="Send prompt now"
              title="Send prompt now"
            >
              {#if running}<LoaderCircle class="size-4 animate-spin" />{:else}<Send class="size-4" />{/if}
            </button>
          {:else}
            <button
              type="button"
              class="btn btn-primary"
              onclick={() => copy(promptText)}
              disabled={!promptText.trim()}
            >
              Copy to clipboard
            </button>
          {/if}
        </div>
      </div>
    </div>
  {/if}
</div>

<!-- Everything that shapes the prompt and the run, minus which AI to use:
     that is the AI way configured in Settings, and the composer bar shows it. -->
<ConfigSheet
  bind:open={sheetOpen}
  title="Analyze &amp; prompt configuration"
  description="The way the analysis runs and the reasoning effort are set once in Settings; change them there."
>
  {#snippet icon()}<SlidersHorizontal class="size-4" />{/snippet}

  <section class="space-y-4 py-2">
    <h3 class="text-xs font-semibold uppercase tracking-wide text-slate-400">Knowledge base</h3>
    <label class="flex cursor-pointer items-center gap-3 rounded-lg border border-[var(--border)] bg-[var(--surface-2)] p-3 transition hover:border-brand-500/50">
      <input type="checkbox" bind:checked={useRag} class="h-4 w-4" />
      <span class="text-sm font-medium">Augment with the knowledge base (RAG)</span>
    </label>
    {#if useRag}
      <div class="space-y-4 pl-1">
        <label class="block space-y-1.5">
          <span class="text-xs font-semibold uppercase tracking-wide text-slate-400">Retrieval query</span>
          <input class="field" bind:value={ragQuery} placeholder="Optional override" />
        </label>
        <label class="block space-y-1.5">
          <span class="text-xs font-semibold uppercase tracking-wide text-slate-400">Roles</span>
          <input class="field" bind:value={ragRoles} placeholder="e.g. admin (comma-separated)" />
        </label>
      </div>
    {/if}
  </section>

  <section class="space-y-4 py-2 mt-6">
    <h3 class="text-xs font-semibold uppercase tracking-wide text-slate-400">Variables</h3>
    <div class="grid gap-4 sm:grid-cols-2">
      <label class="block space-y-1.5">
        <span class="text-xs font-semibold uppercase tracking-wide text-slate-400">Project</span>
        <input class="field" bind:value={vars.project} placeholder="my-service" />
      </label>
      <label class="block space-y-1.5">
        <span class="text-xs font-semibold uppercase tracking-wide text-slate-400">Purpose</span>
        <input class="field" bind:value={vars.purpose} placeholder="web-application" />
      </label>
    </div>
    <label class="block space-y-1.5">
      <span class="text-xs font-semibold uppercase tracking-wide text-slate-400">Focus</span>
      <textarea class="field h-20 resize-none" bind:value={vars.scope} placeholder="the whole repository"></textarea>
    </label>
    <label class="block space-y-1.5">
      <span class="text-xs font-semibold uppercase tracking-wide text-slate-400">Extra instructions</span>
      <textarea class="field h-24 resize-none" bind:value={vars.extra} placeholder="Anything specific to emphasize…"></textarea>
    </label>
  </section>

  <section class="space-y-4 py-2 mt-6">
    <div class="mb-2 flex items-center justify-between">
      <h3 class="text-xs font-semibold uppercase tracking-wide text-slate-400 mb-0">Features in the prompt</h3>
      <span class="chip">{activeCount} on</span>
    </div>
    <ul class="space-y-2">
      {#each features as f (f.id)}
        <li class="flex items-start gap-3 rounded-xl border border-[var(--border)] bg-[var(--surface-2)] p-3 transition {f.supported ? 'hover:border-brand-500/50 cursor-pointer' : 'opacity-70'}">
          <input
            type="checkbox"
            class="mt-1 h-4 w-4"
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

  <section class="space-y-4 py-2 mt-6">
    <div class="mb-2 flex items-center justify-between">
      <h3 class="text-xs font-semibold uppercase tracking-wide text-slate-400 mb-0">Template · {label}</h3>
      <button class="btn btn-ghost text-xs" onclick={resetTemplate}>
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
        <li class="rounded-xl border border-[var(--border)] bg-[var(--surface-2)] p-4 transition hover:border-brand-500/50">
          <div class="flex flex-wrap items-center gap-2">
            <span class="chip">{rec.subject || recInfo(rec).tool || 'prompt'}</span>
            <span
              class={rec.status === 'queued'
                ? 'chip chip-warn'
                : rec.status === 'error'
                  ? 'chip chip-danger'
                  : 'chip chip-success'}
            >
              {rec.status}
            </span>
            <span class="text-xs text-slate-400">{stamp(rec.created_at)}</span>
          </div>
          <p class="mt-1 line-clamp-2 text-xs text-slate-400">{recInfo(rec).resolved}</p>
          <div class="mt-2 flex gap-2">
            <button class="btn btn-ghost text-xs" onclick={() => copyVersion(rec)}>Copy</button>
            <button class="btn btn-danger text-xs" onclick={() => confirmRemoveVersion(rec.id)}>Delete</button>
          </div>
        </li>
      {/each}
    </ul>
  {/if}
</ConfigSheet>

<ConfigSheet
  bind:open={deleteHistoryOpen}
  title="Delete Prompt History"
  description="Are you sure you want to delete this prompt from the history?"
>
  {#snippet icon()}<Trash2 class="size-4" />{/snippet}
  
  <div class="text-sm text-slate-400">
    <p>This will permanently remove this record from the audit log. This action cannot be undone.</p>
  </div>

  {#snippet footer()}
    <button class="btn btn-ghost flex-1" onclick={() => (deleteHistoryOpen = false)}>Cancel</button>
    <button class="btn btn-danger flex-1" onclick={executeRemoveVersion}>Delete</button>
  {/snippet}
</ConfigSheet>
