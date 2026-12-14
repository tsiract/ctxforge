<script lang="ts">
  import { api } from '../lib/api'
  import { app } from '../lib/app.svelte'
  import { router } from '../lib/router.svelte'
  import { SvelteURLSearchParams } from 'svelte/reactivity'
  import FilterChips from '../lib/components/FilterChips.svelte'
  import InfoTooltip from '../components/InfoTooltip.svelte'
  import ChevronDown from '@lucide/svelte/icons/chevron-down'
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

  // The tool list is long, so it is tucked into an accordion instead of a wall
  // of chips; the current tool stays visible in the collapsed header.
  let toolOpen = $state(false)

  let vars = $state({ project: '', purpose: '', scope: '', extra: '' })

  // The chosen tool lives in the URL (?tool=) so the studio is linkable and
  // survives a hard refresh; back/forward re-reads the query.
  let requestedTool = $derived(new SvelteURLSearchParams(router.search).get('tool') ?? '')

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

  // The template is generated from the tool's own conventions; resetting drops
  // any local edits back to that default. ctxforge stores no template.
  async function resetTemplate() {
    try {
      applyTool(await api.prompt(tool))
      app.toast('Template reset to the ' + label + ' default', 'success')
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

  async function copy() {
    try {
      await navigator.clipboard.writeText(resolved)
      app.toast('Prompt copied', 'success')
    } catch {
      app.toast('Copy failed — select and copy manually', 'error')
    }
  }

  async function persist(queue: boolean) {
    saving = true
    try {
      await api.savePrompt({ tool, resolved, queue, delaySeconds: 7200 })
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
    try {
      await navigator.clipboard.writeText(text)
      app.toast('Stored prompt copied', 'success')
    } catch {
      app.toast('Copy failed — select and copy manually', 'error')
    }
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

<div class="space-y-6">
  <header class="flex items-center gap-2">
    <h1 class="text-2xl font-semibold">Prompt studio</h1>
    <InfoTooltip
      text="One prompt, adapted to the tool you actually use. Pick your tool and switch on the capabilities it has activated — the prompt rewrites itself in that tool's idiom."
    />
  </header>

  {#if loading}
    <div class="card p-6 text-slate-400">Loading template…</div>
  {:else}
    <!-- Tool selector: an accordion, so the long tool list stays trimmed until
         the user wants to switch. -->
    <section class="card p-5">
      <button
        type="button"
        class="flex w-full cursor-pointer items-center justify-between gap-3 text-left"
        aria-expanded={toolOpen}
        onclick={() => (toolOpen = !toolOpen)}
      >
        <span class="flex flex-wrap items-center gap-2">
          <h2 class="font-semibold">Your tool</h2>
          {#if label}<span class="chip">{label}</span>{/if}
          <InfoTooltip
            text={cli ? `Launch with \`${cli}\`, then paste this prompt.` : `Open the project in ${label} and use its chat.`}
          />
        </span>
        <ChevronDown class="size-4 shrink-0 text-slate-400 transition-transform {toolOpen ? 'rotate-180' : ''}" />
      </button>
      {#if toolOpen}
        <div class="mt-3">
          <FilterChips param="tool" base="/prompt" options={toolOptions} active={tool} />
        </div>
      {/if}
    </section>

    <div class="grid gap-4 lg:grid-cols-2">
      <!-- Variables -->
      <section class="card space-y-4 p-5">
        <h2 class="font-semibold">Variables</h2>
        <label class="block space-y-1">
          <span class="text-xs uppercase tracking-wide text-slate-400">Project</span>
          <input class="field" bind:value={vars.project} placeholder="my-service" />
        </label>
        <label class="block space-y-1">
          <span class="text-xs uppercase tracking-wide text-slate-400">Purpose</span>
          <input class="field" bind:value={vars.purpose} placeholder="web-application" />
        </label>
        <label class="block space-y-1">
          <span class="text-xs uppercase tracking-wide text-slate-400">Scope</span>
          <input class="field" bind:value={vars.scope} placeholder="src/ and docs/" />
        </label>
        <label class="block space-y-1">
          <span class="text-xs uppercase tracking-wide text-slate-400">Extra instructions</span>
          <textarea class="field h-24 resize-none" bind:value={vars.extra} placeholder="Anything specific to emphasize…"
          ></textarea>
        </label>
      </section>

      <!-- Tool features -->
      <section class="card space-y-3 p-5">
        <div class="flex items-center justify-between">
          <span class="flex items-center gap-2">
            <h2 class="font-semibold">Features in the prompt</h2>
            <InfoTooltip
              text={`Derived from what ${label} documents. Switch on whichever you have activated; the prompt only mentions those.`}
            />
          </span>
          <span class="chip">{activeCount} on</span>
        </div>
        <ul class="space-y-2">
          {#each features as f (f.id)}
            <li class="flex items-start gap-3 rounded-xl border border-slate-700/40 bg-slate-900/30 p-3">
              <input
                type="checkbox"
                class="mt-1"
                checked={!!enabled[f.id]}
                disabled={!f.supported}
                onchange={(e) => (enabled = { ...enabled, [f.id]: e.currentTarget.checked })}
              />
              <div class="min-w-0 flex-1">
                <div class="flex flex-wrap items-center gap-2">
                  <span class="font-medium">{f.label}</span>
                  {#if !f.supported}<span class="chip">unavailable</span>{/if}
                </div>
                <p class="text-xs text-slate-400">{f.detail || 'No documented capability for this tool.'}</p>
              </div>
            </li>
          {/each}
        </ul>
      </section>
    </div>

    <!-- Template -->
    <section class="card space-y-4 p-5">
      <div class="flex items-center justify-between">
        <span class="flex items-center gap-2">
          <h2 class="font-semibold">Template · {label}</h2>
          <InfoTooltip
            text={'Placeholders: {{tools}} (switched-on features), {{project}}, {{purpose}}, {{scope}}, {{extra}}.'}
          />
        </span>
        <button class="btn btn-ghost text-xs" onclick={resetTemplate} disabled={saving}>Reset to default</button>
      </div>
      <textarea class="field h-56 resize-y font-mono text-xs" bind:value={template} spellcheck="false"></textarea>
    </section>

    <!-- Resolved -->
    <section class="card p-5">
      <div class="mb-3 flex flex-wrap items-center justify-between gap-2">
        <h2 class="font-semibold">Resolved prompt · {label}</h2>
        <div class="flex flex-wrap gap-2">
          <button class="btn btn-ghost text-xs" onclick={copy}>Copy</button>
          <button class="btn btn-ghost text-xs" onclick={() => persist(false)} disabled={saving}>Submit now</button>
          <button class="btn btn-primary text-xs" onclick={() => persist(true)} disabled={saving}>Queue (2h)</button>
        </div>
      </div>
      <pre
        class="max-h-96 overflow-auto whitespace-pre-wrap rounded-xl border border-slate-700/40 bg-slate-950/60 p-4 text-sm text-slate-200">{resolved}</pre>
    </section>

    <!-- Prompt history: the audited prompt.submit processes, newest first. -->
    <section class="card p-5">
      <div class="mb-3 flex items-center justify-between">
        <span class="flex items-center gap-2">
          <h2 class="font-semibold">Prompt history</h2>
          <InfoTooltip
            text="Submitting or queueing a prompt logs it here as an audited process — this history is the audit log, not a saved-template store."
          />
        </span>
        <span class="chip">{history.length} submissions</span>
      </div>
      {#if history.length === 0}
        <p class="text-sm text-slate-400">No prompts submitted yet.</p>
      {:else}
        <ul class="divide-y divide-slate-700/40">
          {#each history as rec (rec.id)}
            <li class="flex flex-wrap items-center justify-between gap-3 py-3">
              <div class="min-w-0">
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
                <p class="mt-1 line-clamp-1 text-xs text-slate-400">{recInfo(rec).resolved}</p>
              </div>
              <div class="flex gap-2">
                <button class="btn btn-ghost text-xs" onclick={() => copyVersion(rec)}>Copy</button>
                <button class="btn btn-danger text-xs" onclick={() => removeVersion(rec.id)}>Delete</button>
              </div>
            </li>
          {/each}
        </ul>
      {/if}
    </section>
  {/if}
</div>
