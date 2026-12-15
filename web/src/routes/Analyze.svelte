<script lang="ts">
  import { api } from '../lib/api'
  import { app } from '../lib/app.svelte'
  import type { Models, PromptTool } from '../lib/types'

  let models = $state<Pick<Models, 'embedding' | 'chat'>>({ embedding: [], chat: [] })
  let loadingModels = $state(true)
  let engine = $state('ollama')
  let chatModel = $state('')
  let embeddingModel = $state('')
  let effort = $state('medium')
  let useRag = $state(true)
  let ragQuery = $state('')
  let ragRoles = $state('')
  let prompt = $state('')

  // The agent engine launches a documented tool's headless CLI, so the choices
  // come from the registry rather than a free-text box.
  let agentTools = $state<PromptTool[]>([])
  let agentTool = $state('')
  let selectedAgent = $derived(agentTools.find((t) => t.id === agentTool))

  let running = $state(false)
  let log = $state<string[]>([])
  let output = $state('')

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

  async function loadAgentTools() {
    try {
      const p = await api.prompt()
      agentTools = (p.tools ?? []).filter((t) => t.cli)
      agentTool = agentTools[0]?.id ?? ''
    } catch (e) {
      app.toast((e as Error).message, 'error')
    }
  }
  void loadAgentTools()

  async function loadPrompt() {
    try {
      const p = await api.prompt()
      const facts = await api.facts().catch(() => null)
      prompt = p.template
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

  function push(entry: string) {
    log = [...log, entry]
  }

  async function run() {
    if (running) return
    running = true
    log = []
    output = ''
    try {
      const res = await fetch('/api/analyze', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        credentials: 'same-origin',
        body: JSON.stringify({
          engine,
          model: engine === 'agent' ? agentTool : chatModel,
          embeddingModel,
          effort,
          prompt,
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
          if (evt.type === 'delta') output += evt.data
          else if (evt.type === 'log') push(evt.data)
          else if (evt.type === 'error') app.toast(evt.data, 'error')
        }
      }
      app.toast('Analysis finished', 'success')
    } catch (e) {
      app.toast((e as Error).message, 'error')
    } finally {
      running = false
    }
  }
</script>

<div class="space-y-6">
  <header>
    <h1 class="text-2xl font-semibold">Analyze</h1>
    <p class="text-sm text-slate-400">Pick a model and run the investigation against your facts and knowledge base.</p>
  </header>

  <section class="grid gap-4 lg:grid-cols-3">
    <div class="card space-y-4 p-5 lg:col-span-1">
      <h2 class="font-semibold">Model</h2>
      <div class="flex gap-2">
        <button
          class="chip {engine === 'ollama' ? 'border-brand-500 bg-brand-500/20 text-white' : ''}"
          onclick={() => (engine = 'ollama')}
        >
          Ollama (local)
        </button>
        <button
          class="chip {engine === 'agent' ? 'border-brand-500 bg-brand-500/20 text-white' : ''}"
          onclick={() => (engine = 'agent')}
        >
          Agent CLI
        </button>
      </div>

      {#if engine === 'ollama'}
        {#if loadingModels}
          <p class="text-sm text-slate-400">Querying Ollama…</p>
        {:else if models.chat.length === 0}
          <p class="text-sm text-amber-400">No models found. Is Ollama running? Set the URL in Settings.</p>
        {:else}
          <label class="block space-y-1">
            <span class="text-xs uppercase tracking-wide text-slate-400">Chat model</span>
            <select class="field" bind:value={chatModel}>
              {#each models.chat as m (m)}<option value={m}>{m}</option>{/each}
            </select>
          </label>
          <label class="block space-y-1">
            <span class="text-xs uppercase tracking-wide text-slate-400">Embedding model</span>
            <select class="field" bind:value={embeddingModel}>
              {#each models.embedding as m (m)}<option value={m}>{m}</option>{/each}
            </select>
          </label>
        {/if}
      {:else}
        <label class="block space-y-1">
          <span class="text-xs uppercase tracking-wide text-slate-400">Agent CLI</span>
          <select class="field" bind:value={agentTool}>
            {#each agentTools as t (t.id)}
              <option value={t.id}>{t.label} — {t.cli}</option>
            {/each}
          </select>
        </label>
        {#if selectedAgent}
          <p class="text-xs text-slate-400">
            Runs <code>{selectedAgent.cli}</code> headless.
            {#if selectedAgent.install}
              Not installed?
              <a class="underline" href={selectedAgent.install} target="_blank" rel="noreferrer">
                Install {selectedAgent.cli}
              </a>
            {/if}
          </p>
        {/if}
      {/if}

      <label class="block space-y-1">
        <span class="text-xs uppercase tracking-wide text-slate-400">Reasoning effort</span>
        <select class="field" bind:value={effort}>
          <option value="low">low</option>
          <option value="medium">medium</option>
          <option value="high">high</option>
          <option value="max">max</option>
        </select>
      </label>

      <label class="flex items-center gap-2 text-sm">
        <input type="checkbox" bind:checked={useRag} />
        <span>Augment with knowledge base (RAG)</span>
      </label>
      {#if useRag}
        <input class="field" bind:value={ragQuery} placeholder="Retrieval query (optional)" />
        <input class="field" bind:value={ragRoles} placeholder="roles for retrieval (comma-separated)" />
      {/if}

      <button class="btn btn-primary w-full justify-center" onclick={run} disabled={running}>
        {running ? 'Running…' : 'Run analysis'}
      </button>
    </div>

    <div class="card space-y-3 p-5 lg:col-span-2">
      <div class="flex items-center justify-between">
        <h2 class="font-semibold">Prompt</h2>
        <button class="btn btn-ghost text-xs" onclick={loadPrompt}>Reload</button>
      </div>
      <textarea class="field h-40 resize-none font-mono text-xs" bind:value={prompt} spellcheck="false"></textarea>

      <div class="flex items-center justify-between pt-2">
        <h2 class="font-semibold">Output</h2>
        {#if output}
          <span class="chip">{output.length} chars</span>
        {/if}
      </div>
      <pre
        class="max-h-80 min-h-[8rem] overflow-auto whitespace-pre-wrap rounded-xl border border-slate-700/40 bg-slate-950/60 p-4 text-sm text-slate-200">{output ||
          'Run an analysis to see the model output here.'}</pre>

      {#if log.length}
        <details class="rounded-xl border border-slate-700/40 bg-slate-900/40 p-3 text-xs text-slate-400">
          <summary class="cursor-pointer">Activity log ({log.length})</summary>
          <ul class="mt-2 space-y-1">
            {#each log as line, i (i)}<li class="font-mono">› {line}</li>{/each}
          </ul>
        </details>
      {/if}
    </div>
  </section>
</div>
