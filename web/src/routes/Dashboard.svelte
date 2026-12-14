<script lang="ts">
  import { api } from '../lib/api'
  import { app } from '../lib/app.svelte'
  import type { DocumentInfo, Facts, Progress, SetupStatus } from '../lib/types'
  import Link from '../components/Link.svelte'

  let facts = $state<Facts | null>(null)
  let progress = $state<Progress | null>(null)
  let docs = $state<DocumentInfo[]>([])
  let setup = $state<SetupStatus | null>(null)
  let loading = $state(true)
  let initializing = $state(false)

  async function load() {
    loading = true
    try {
      const [f, p, d, s] = await Promise.allSettled([api.facts(), api.progress(), api.documents(), api.setupStatus()])
      if (f.status === 'fulfilled') facts = f.value
      if (p.status === 'fulfilled') progress = p.value
      if (d.status === 'fulfilled') docs = d.value ?? []
      if (s.status === 'fulfilled') setup = s.value
    } catch (e) {
      app.toast((e as Error).message, 'error')
    } finally {
      loading = false
    }
  }

  void load()

  // Initialize Now runs the same server-side setup `ctxforge init` runs, so the
  // project ends up initialized exactly as it would from the terminal.
  async function initialize() {
    initializing = true
    try {
      setup = await api.initialize()
      app.toast(`Project initialized${setup.agent ? ` for ${setup.agent}` : ''}.`, 'success')
    } catch (e) {
      app.toast((e as Error).message, 'error')
    } finally {
      initializing = false
    }
  }

  let purpose = $derived(facts?.purpose ?? null)
  let languages = $derived(
    (facts?.languages ?? [])
      .slice()
      .sort((a, b) => b.count - a.count)
      .slice(0, 6)
  )
  let frameworks = $derived((facts?.frameworks ?? []).slice(0, 6))
  let doneCount = $derived((progress?.documents ?? []).filter((d) => d.status === 'present').length)
  let totalDocs = $derived((progress?.documents ?? []).length)
  let pct = $derived(totalDocs ? Math.round((doneCount / totalDocs) * 100) : 0)
</script>

<div class="space-y-6">
  <header>
    <h1 class="text-2xl font-semibold">Dashboard</h1>
    <p class="text-sm text-slate-400">One screen for facts, knowledge and reconstruction progress.</p>
  </header>

  {#if setup && !setup.initialized}
    <div class="card flex w-full flex-wrap items-center gap-3 border-amber-400/30 bg-amber-400/5 px-4 py-3 text-sm">
      <span class="flex-1">
        This project doesn't have the ctxforge initialization yet. Run it to install the analysis skill and scaffold the
        config.
      </span>
      <button class="btn btn-primary whitespace-nowrap" onclick={initialize} disabled={initializing}>
        {initializing ? 'Initializing…' : 'Initialize Now'}
      </button>
    </div>
  {/if}

  {#if loading}
    <div class="card p-6 text-slate-400">Loading project facts…</div>
  {:else}
    <section class="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
      <div class="card p-5">
        <div class="text-xs uppercase tracking-wide text-slate-400">Purpose</div>
        <div class="mt-2 text-xl font-semibold">{purpose?.kind ?? 'unknown'}</div>
        {#if purpose}<div class="mt-1 text-xs text-slate-400">confidence: {purpose.confidence}</div>{/if}
      </div>
      <div class="card p-5">
        <div class="text-xs uppercase tracking-wide text-slate-400">Files scanned</div>
        <div class="mt-2 text-xl font-semibold">{facts?.totals?.files ?? 0}</div>
        <div class="mt-1 text-xs text-slate-400">{facts?.totals?.truncated ? 'scan truncated' : 'full scan'}</div>
      </div>
      <div class="card p-5">
        <div class="text-xs uppercase tracking-wide text-slate-400">Indexed documents</div>
        <div class="mt-2 text-xl font-semibold">{docs.length}</div>
        <div class="mt-1 text-xs text-slate-400">{docs.reduce((a, d) => a + (d.chunks ?? 0), 0)} chunks</div>
      </div>
      <div class="card p-5">
        <div class="text-xs uppercase tracking-wide text-slate-400">Docs covered</div>
        <div class="mt-2 text-xl font-semibold">{pct}%</div>
        <div class="mt-1 h-1.5 overflow-hidden rounded-full bg-slate-700">
          <div class="h-full rounded-full bg-brand-500 transition-all" style="width:{pct}%"></div>
        </div>
      </div>
    </section>

    <section class="grid gap-4 lg:grid-cols-2">
      <div class="card p-5">
        <h2 class="mb-3 font-semibold">Languages</h2>
        {#if languages.length}
          <div class="flex flex-wrap gap-2">
            {#each languages as l (l.name)}<span class="chip">{l.name} · {l.count}</span>{/each}
          </div>
        {:else}
          <p class="text-sm text-slate-400">No language files detected.</p>
        {/if}
        <h2 class="mb-3 mt-5 font-semibold">Frameworks</h2>
        {#if frameworks.length}
          <div class="flex flex-wrap gap-2">
            {#each frameworks as fw (fw.id)}<span class="chip">{fw.name}</span>{/each}
          </div>
        {:else}
          <p class="text-sm text-slate-400">No declared frameworks detected.</p>
        {/if}
      </div>

      <div class="card p-5">
        <h2 class="mb-3 font-semibold">Jump back in</h2>
        <div class="grid gap-3 sm:grid-cols-2">
          <Link href="/knowledge" class="card block p-4 transition hover:border-brand-500/50">
            <div class="text-lg">❐</div>
            <div class="mt-1 font-medium">Knowledge base</div>
            <div class="text-xs text-slate-400">Upload files, connect Jira/Confluence</div>
          </Link>
          <Link href="/progress" class="card block p-4 transition hover:border-brand-500/50">
            <div class="text-lg">▤</div>
            <div class="mt-1 font-medium">Progress & gaps</div>
            <div class="text-xs text-slate-400">What is documented, what is missing</div>
          </Link>
          <Link href="/prompt" class="card block p-4 transition hover:border-brand-500/50">
            <div class="text-lg">✎</div>
            <div class="mt-1 font-medium">Prompt studio</div>
            <div class="text-xs text-slate-400">One prompt, every AI tool</div>
          </Link>
          <Link href="/analyze" class="card block p-4 transition hover:border-brand-500/50">
            <div class="text-lg">⚡</div>
            <div class="mt-1 font-medium">Analyze</div>
            <div class="text-xs text-slate-400">Pick a model and run the investigation</div>
          </Link>
        </div>
      </div>
    </section>

    {#if purpose?.reasons?.length}
      <section class="card p-5">
        <h2 class="mb-2 font-semibold">Why this purpose</h2>
        <ul class="list-inside list-disc space-y-1 text-sm text-slate-300">
          {#each purpose.reasons as r (r)}<li>{r}</li>{/each}
        </ul>
      </section>
    {/if}
  {/if}
</div>
