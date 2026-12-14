<script lang="ts">
  // Prompt studio, as a chat. The assistant turn is the resolved prompt for the
  // chosen tool; the composer lets the user add instructions that regenerate it
  // in place. Everything that configures the prompt — the tool, its variables,
  // the switchable features and the template — lives in a sliding sheet so the
  // surface stays as compact as a chat box.
  import { api } from '../lib/api'
  import { app } from '../lib/app.svelte'
  import { router } from '../lib/router.svelte'
  import { SvelteURLSearchParams } from 'svelte/reactivity'
  import FilterChips from '../lib/components/FilterChips.svelte'
  import InfoTooltip from '../components/InfoTooltip.svelte'
  import ChatThread from '../components/chat/ChatThread.svelte'
  import ChatComposer from '../components/chat/ChatComposer.svelte'
  import ConfigSheet from '../components/ConfigSheet.svelte'
  import { nextId, type ChatMessage } from '../components/chat/types'
  import SlidersHorizontal from '@lucide/svelte/icons/sliders-horizontal'
  import Copy from '@lucide/svelte/icons/copy'
  import Clock from '@lucide/svelte/icons/clock'
  import RotateCcw from '@lucide/svelte/icons/rotate-ccw'
  import type { Event, PromptFeature, PromptTool, PromptView } from '../lib/types'

  let tools = $state<PromptTool[]>([])
  let tool = $state('')
  let label = $state('')
  let cli = $state('')
  let template = $state('')
  let features = $state<PromptFeature[]>([])
  let enabled = $state<Record<string, boolean>>({})
  let history = $state<Event[]>([])
  let loading = $state(true)
  let saving = $state(false)
  let sheetOpen = $state(false)
  let historyOpen = $state(false)
  let draft = $state('')

  let vars = $state({ project: '', purpose: '', scope: '', extra: '' })

  // The thread. Every assistant turn renders the resolved prompt as it stood
  // when that turn was added, so each send leaves a readable history of how the
  // prompt evolved. The live turn is kept in sync below as configuration moves.
  let messages = $state<ChatMessage[]>([])

  // The chosen tool lives in the URL (?tool=) so the studio is linkable and
  // survives a hard refresh; back/forward re-reads the query.
  let requestedTool = $derived(new SvelteURLSearchParams(router.search).get('tool') ?? '')

  const SYSTEM_HINT =
    'Describe your project or add instructions below — the prompt is rewritten in your tool’s own idiom. Submit or queue it when you are happy.'

  // applyTool swaps the studio to a tool's idiom: its template and the
  // capabilities it actually documents. Unsupported features are shown but
  // cannot be switched on, so the prompt never claims tooling the tool lacks.
  function applyTool(p: PromptView) {
    tool = p.tool
    label = p.label
    cli = p.cli
    template = p.template
    features = p.features ?? []
    const next: Record<string, boolean> = {}
    for (const f of features) if (f.supported) next[f.id] = true
    enabled = next
    seedThread()
  }

  // A fresh thread for the current tool: a quiet banner and the resolved prompt.
  function seedThread() {
    messages = [
      { id: nextId('sys'), role: 'system', text: `Adapted for ${label || 'your tool'}` },
      {
        id: nextId('a'),
        role: 'assistant',
        text: resolved,
        meta: `Resolved prompt · ${label || 'tool'}`,
        markdown: false
      }
    ]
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

  let toolOptions = $derived(tools.map((t) => ({ value: t.id, label: t.label })))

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

  // Keep the live (last) assistant turn in step with the resolved prompt as the
  // sheet's variables, features and template change.
  $effect(() => {
    const r = resolved
    const last = messages[messages.length - 1]
    if (last && last.role === 'assistant') last.text = r
  })

  // Sending folds the text into {{extra}} and appends a user turn plus a fresh
  // assistant turn carrying the recomputed prompt.
  function send(text: string) {
    messages.push({ id: nextId('u'), role: 'user', text })
    vars.extra = vars.extra ? `${vars.extra}\n${text}` : text
    messages.push({
      id: nextId('a'),
      role: 'assistant',
      text: '',
      meta: `Resolved prompt · ${label || 'tool'}`,
      markdown: false
    })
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
      <h1 class="text-xl font-semibold">Prompt studio</h1>
      <InfoTooltip
        text="One prompt, adapted to the tool you actually use. Pick your tool and switch on the capabilities it has activated — the prompt rewrites itself in that tool's idiom."
      />
      {#if label}<span class="chip">{label}</span>{/if}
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
      {#snippet empty()}
        <p class="chat-empty">Choose your tool from Configure, then treat the prompt like a chat.</p>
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
          {label || 'Configure'}
          <span class="text-slate-500">· {activeCount} features</span>
        </button>
      {/snippet}
    </ChatComposer>
  {/if}
</div>

<!-- Everything that configures the prompt: tool, variables, features, template
     and the audited submission history. -->
<ConfigSheet
  bind:open={sheetOpen}
  title="Prompt configuration"
  description={cli
    ? `Launch with \`${cli}\`, then paste the prompt.`
    : `Open the project in ${label} and use its chat.`}
>
  {#snippet icon()}<SlidersHorizontal class="size-4" />{/snippet}

  <section>
    <span class="sheet-label">Tool</span>
    <FilterChips param="tool" base="/prompt" options={toolOptions} active={tool} />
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
      <span class="mb-1 block text-xs text-slate-400">Scope</span>
      <input class="field" bind:value={vars.scope} placeholder="src/ and docs/" />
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
