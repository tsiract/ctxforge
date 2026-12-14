<script lang="ts">
  // Analyze, as a chat. The composer is the investigation brief; the assistant
  // turn is the model's output, rendered live as the server streams NDJSON
  // deltas — the UI never waits for the whole response before painting. Model,
  // engine, effort and RAG knobs live in the sliding sheet so the console stays
  // as uncluttered as the Prompt studio (both share the chat components).
  import { api } from '../lib/api'
  import { app } from '../lib/app.svelte'
  import { router, navigate } from '../lib/router.svelte'
  import { SvelteURLSearchParams } from 'svelte/reactivity'
  import * as Tabs from '$lib/components/ui/tabs'
  import InfoTooltip from '../components/InfoTooltip.svelte'
  import ChatThread from '../components/chat/ChatThread.svelte'
  import ChatComposer from '../components/chat/ChatComposer.svelte'
  import ConfigSheet from '../components/ConfigSheet.svelte'
  import { nextId, type ChatMessage } from '../components/chat/types'
  import SlidersHorizontal from '@lucide/svelte/icons/sliders-horizontal'
  import Sparkles from '@lucide/svelte/icons/sparkles'
  import type { Models } from '../lib/types'

  let models = $state<Pick<Models, 'embedding' | 'chat'>>({ embedding: [], chat: [] })
  let loadingModels = $state(true)
  let chatModel = $state('')
  let embeddingModel = $state('')
  let effort = $state('medium')
  let useRag = $state(true)
  let ragQuery = $state('')
  let ragRoles = $state('')
  let sheetOpen = $state(false)
  let draft = $state('')
  let defaultPrompt = $state('')

  let messages = $state<ChatMessage[]>([])
  let running = $state(false)

  // The engine is a real tab (?engine=) so it is linkable and survives a hard
  // refresh; back/forward re-reads the query. Agent CLI is the default — the
  // skill is what does the reverse-engineering work, and a local LLM is the
  // opt-in alternative.
  const ENGINES = ['agent', 'llm']
  let engine = $derived.by(() => {
    const e = new SvelteURLSearchParams(router.search).get('engine') ?? 'agent'
    return ENGINES.includes(e) ? e : 'agent'
  })

  let engineLabel = $derived(engine === 'agent' ? 'Agent CLI' : 'Local LLM')

  function setEngine(value: string) {
    const p = new SvelteURLSearchParams(router.search)
    if (value === 'agent') p.delete('engine')
    else p.set('engine', value)
    const qs = p.toString()
    navigate('/analyze' + (qs ? `?${qs}` : ''))
  }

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

  async function loadPrompt() {
    try {
      const p = await api.prompt()
      const facts = await api.facts().catch(() => null)
      defaultPrompt = p.template
        .replaceAll('{{tools}}', '')
        .replaceAll('{{project}}', facts?.root ?? 'this project')
        .replaceAll('{{purpose}}', facts?.purpose?.kind ?? 'unknown')
        .replaceAll('{{scope}}', 'the whole repository')
        .replaceAll('{{extra}}', '')
    } catch (e) {
      app.toast((e as Error).message, 'error')
    }
  }
  void loadPrompt()

  function runDefault() {
    if (!defaultPrompt || running) return
    void run(defaultPrompt)
  }

  // run streams one analysis. Deltas are appended to the live assistant turn as
  // they arrive so the output is buffered progressively, never held back for the
  // full response.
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
</script>

<div class="chat-page">
  <header class="mb-1 flex flex-wrap items-center justify-between gap-2">
    <div class="flex items-center gap-2">
      <h1 class="text-xl font-semibold">Analyze</h1>
      <InfoTooltip
        text="Ask the model to investigate your facts and knowledge base. The output streams in as it is produced."
      />
      <span class="chip">{engineLabel}</span>
    </div>
    <button class="chat-tool" onclick={() => (sheetOpen = true)}>
      <SlidersHorizontal class="size-3.5" />
      Configure
    </button>
  </header>

  <ChatThread {messages}>
    {#snippet empty()}
      <div class="chat-empty">
        <Sparkles class="mx-auto mb-3 size-6 text-brand-500" />
        <p>Describe what to investigate, or start from the default reverse-engineering prompt.</p>
        <button class="btn btn-ghost mt-3" onclick={runDefault} disabled={!defaultPrompt}>
          Run the default prompt
        </button>
      </div>
    {/snippet}
  </ChatThread>

  <ChatComposer
    bind:value={draft}
    placeholder="Describe what to analyze…"
    hint="Enter to send · Shift+Enter for a new line. Output streams in below."
    sendLabel="Run analysis"
    busy={running}
    onsubmit={(text: string) => run(text)}
  >
    {#snippet leading()}
      <button class="chat-tool" onclick={() => (sheetOpen = true)}>
        <SlidersHorizontal class="size-3.5" />
        {engineLabel}{chatModel ? ` · ${chatModel}` : ''}
      </button>
      <button class="chat-tool" onclick={() => (draft = defaultPrompt)} disabled={!defaultPrompt}>
        Default prompt
      </button>
    {/snippet}
  </ChatComposer>
</div>

<ConfigSheet
  bind:open={sheetOpen}
  title="Analyze configuration"
  description="Choose the engine and model, then how the knowledge base is consulted."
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

  {#snippet footer()}
    <button class="btn btn-ghost w-full justify-center" onclick={() => (sheetOpen = false)}>Done</button>
  {/snippet}
</ConfigSheet>
