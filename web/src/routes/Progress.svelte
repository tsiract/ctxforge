<script lang="ts">
  import { api, clearRequestCache } from '../lib/api'
  import { app } from '../lib/app.svelte'
  import type { Progress } from '../lib/types'
  import InfoTooltip from '../components/InfoTooltip.svelte'

  let progress = $state<Progress | null>(null)
  let loading = $state(true)

  async function load() {
    loading = true
    try {
      progress = await api.progress()
    } catch (e) {
      app.toast((e as Error).message, 'error')
    } finally {
      loading = false
    }
  }
  void load()

  let done = $derived((progress?.documents ?? []).filter((d) => d.status === 'present'))
  let missing = $derived((progress?.documents ?? []).filter((d) => d.status !== 'present'))
  let pct = $derived(
    (progress?.documents ?? []).length ? Math.round((done.length / progress!.documents.length) * 100) : 0
  )
</script>

<div class="space-y-6">
  <header class="flex flex-wrap items-end justify-between gap-3">
    <div class="flex items-center gap-2">
      <h1 class="text-2xl font-semibold">Progress &amp; gaps</h1>
      <InfoTooltip text="Documented deliverables versus what is still missing." />
    </div>
    <button
      class="btn btn-ghost"
      onclick={() => {
        clearRequestCache()
        void load()
      }}
    >
      Refresh
    </button>
  </header>

  {#if loading}
    <div class="card p-6 text-slate-400">Scanning reconstruction output…</div>
  {:else}
    <section class="card p-5">
      <div class="flex items-center justify-between text-sm">
        <span class="font-medium">{done.length} of {progress?.documents?.length ?? 0} documents present</span>
        <span class="text-slate-400">{pct}%</span>
      </div>
      <div class="mt-3 h-2 overflow-hidden rounded-full bg-slate-700">
        <div
          class="h-full rounded-full bg-gradient-to-r from-brand-500 to-accent-400 transition-all"
          style="width:{pct}%"
        ></div>
      </div>
      <div class="mt-2 flex flex-wrap items-center justify-between gap-2 text-xs text-slate-500">
        <span>Output directory: {progress?.outputDir ?? '.ai-context/reconstruction'}</span>
        {#if (progress?.expanded ?? 0) > 0}
          <span class="flex items-center gap-1">
            <span class="chip">{progress?.expanded} sub-documents</span>
            <InfoTooltip
              text="A large document is expanded into a folder — for example product-overview.md becomes product-overview/ with numbered sub-documents. These are counted separately."
            />
          </span>
        {/if}
      </div>
    </section>

    <div class="grid gap-4 lg:grid-cols-2">
      <section class="card p-5">
        <h2 class="mb-3 font-semibold text-emerald-400">Present</h2>
        {#if done.length === 0}
          <p class="text-sm text-slate-400">No reconstruction documents found yet.</p>
        {:else}
          <ul class="space-y-2">
            {#each done as doc (doc.name)}
              <li class="text-sm">
                <div class="flex items-center gap-2">
                  <span class="text-emerald-400">✔</span>
                  <span class="font-mono text-xs">{doc.name}</span>
                  {#if doc.children?.length}
                    <span class="chip text-[0.65rem]">expanded · {doc.children.length}</span>
                  {/if}
                </div>
                {#if doc.children?.length}
                  <ul class="mt-1 ml-6 space-y-0.5 border-l border-border pl-3">
                    {#each doc.children as child (child)}
                      <li class="font-mono text-xs text-slate-400">{child}</li>
                    {/each}
                  </ul>
                {/if}
              </li>
            {/each}
          </ul>
        {/if}
      </section>

      <section class="card p-5">
        <h2 class="mb-3 font-semibold text-amber-400">Gaps</h2>
        {#if missing.length === 0}
          <p class="text-sm text-slate-400">Every expected document is present.</p>
        {:else}
          <ul class="space-y-2">
            {#each missing as doc (doc.name)}
              <li class="flex items-start gap-2 text-sm">
                <span class="mt-0.5 text-amber-400">○</span>
                <div>
                  <div class="font-mono text-xs">{doc.name}</div>
                  {#if doc.why}<div class="text-xs text-slate-400">{doc.why}</div>{/if}
                </div>
              </li>
            {/each}
          </ul>
        {/if}
      </section>
    </div>
  {/if}
</div>
