<script lang="ts">
  import { api, clearRequestCache } from '../lib/api'
  import { app } from '../lib/app.svelte'
  import { router } from '../lib/router.svelte'
  import { SvelteURLSearchParams } from 'svelte/reactivity'
  import FilterChips from '../lib/components/FilterChips.svelte'
  import InfoTooltip from '../components/InfoTooltip.svelte'
  import type { Question, QuestionsResponse } from '../lib/types'

  // The ctxforge-analyze investigation raises these questions; the UI mirrors
  // the CLI by letting the user read and answer them. It never authors a
  // question and never invents an answer. Answers persist under
  // .ai-context/questions/ so the agent reads them on its next session.
  let data = $state<QuestionsResponse>({ questions: [], open: 0, dir: '' })
  let loading = $state(true)
  let busy = $state('')
  let drafts = $state<Record<string, string>>({})
  let respondents = $state<Record<string, string>>({})

  // The status filter lives in the URL (?status=) so a filtered view is
  // linkable and survives a reload — browser back/forward re-reads the query.
  let filter = $derived(new SvelteURLSearchParams(router.search).get('status') ?? '')

  let questions = $derived(filter ? data.questions.filter((q) => q.status === filter) : data.questions)

  const statusOptions: { value: string; label: string }[] = [
    { value: '', label: 'All' },
    { value: 'open', label: 'Open' },
    { value: 'answered', label: 'Answered' },
    { value: 'deferred', label: 'Deferred' },
    { value: 'unknown', label: 'Unknown' }
  ]

  const statusChip: Record<string, string> = {
    open: 'chip chip-warn',
    answered: 'chip chip-success',
    deferred: 'chip',
    unknown: 'chip',
    superseded: 'chip',
    resolved: 'chip chip-success'
  }

  async function load() {
    loading = true
    try {
      data = await api.questions()
      const next: Record<string, string> = {}
      for (const q of data.questions) next[q.id] = q.answer ?? ''
      drafts = next
    } catch (e) {
      app.toast((e as Error).message, 'error')
    } finally {
      loading = false
    }
  }
  void load()

  async function answer(q: Question) {
    const text = (drafts[q.id] ?? '').trim()
    if (!text) {
      app.toast('Write an answer first', 'error')
      return
    }
    busy = q.id
    try {
      await api.answerQuestion(q.id, { answer: text, respondent: respondents[q.id] ?? '' })
      app.toast('Answer recorded for the investigation', 'success')
      await load()
    } catch (e) {
      app.toast((e as Error).message, 'error')
    } finally {
      busy = ''
    }
  }
</script>

<div class="space-y-6">
  <header class="flex flex-wrap items-end justify-between gap-3">
    <div class="flex items-center gap-2">
      <h1 class="text-2xl font-semibold">Questions remaining</h1>
      <InfoTooltip
        text="The investigation raises these when it cannot infer something from the code. You supply the answer; the agent reads it back on its next session."
      />
    </div>
    <div class="flex flex-wrap items-center gap-2">
      <span class="chip">{data.open} open</span>
      <span class="chip">{data.questions.length} total</span>
      <button
        class="btn btn-ghost text-xs"
        onclick={() => {
          clearRequestCache()
          void load()
        }}
        disabled={loading}
      >
        Refresh
      </button>
    </div>
  </header>

  {#if data.dir}
    <div class="card flex flex-wrap items-center justify-between gap-3 p-4 text-sm">
      <span>
        Questions live in the project at <code class="rounded bg-[var(--surface-2)] px-1">{data.dir}</code> — the same files the
        CLI and the skill use.
      </span>
    </div>
  {/if}

  <!-- Filters: state is in the URL, not hidden in globals. -->
  <section class="card p-4">
    <FilterChips param="status" base="/questions" label="Status" options={statusOptions} />
  </section>

  <section class="card p-5">
    {#if loading}
      <p class="text-sm text-slate-400">Loading…</p>
    {:else if questions.length === 0}
      <p class="text-sm text-slate-400">
        {data.questions.length === 0
          ? 'The investigation has not raised any questions yet. Run the ctxforge-analyze skill and any open questions will appear here.'
          : 'No questions match this filter.'}
      </p>
    {:else}
      <ul class="space-y-4">
        {#each questions as q (q.id)}
          <li class="rounded-xl border border-[var(--border)] bg-[var(--surface-2)] p-4">
            <div class="flex flex-wrap items-center gap-2">
              <span class={statusChip[q.status] ?? 'chip'}>{q.status}</span>
              {#if q.priority}<span class="chip">{q.priority}</span>{/if}
              <span class="text-xs text-slate-400">{q.id}</span>
            </div>

            <p class="mt-2 font-medium">{q.question}</p>
            {#if q.why}<p class="mt-1 text-sm text-slate-400">{q.why}</p>{/if}

            {#if q.affects || q.references}
              <div class="mt-1 flex flex-wrap gap-3 text-xs text-slate-400">
                {#if q.affects}<span>affects: {q.affects}</span>{/if}
                {#if q.references}<span>refs: {q.references}</span>{/if}
              </div>
            {/if}

            <div class="mt-4 space-y-3 border-t border-[var(--border)] pt-4">
              <label class="block space-y-1.5">
                <span class="text-xs font-semibold uppercase tracking-wide text-slate-400">Your answer <span class="text-danger">*</span></span>
                <textarea
                  class="field h-24 resize-y"
                  bind:value={drafts[q.id]}
                  placeholder="Provide the context or clarification requested…"
                ></textarea>
              </label>
              
              <div class="flex flex-wrap items-end gap-3">
                <label class="block flex-1 space-y-1.5 sm:max-w-[14rem]">
                  <span class="text-xs font-semibold uppercase tracking-wide text-slate-400">Respondent name</span>
                  <input class="field" bind:value={respondents[q.id]} placeholder="Optional" />
                </label>
                
                <button class="btn btn-primary" onclick={() => answer(q)} disabled={busy === q.id}>
                  {busy === q.id ? 'Saving…' : q.answer ? 'Update answer' : 'Record answer'}
                </button>
              </div>
              
              {#if q.date}
                <div class="text-xs text-slate-400">
                  Answered {q.date}{q.respondent ? ` · ${q.respondent}` : ''}
                </div>
              {/if}
            </div>
          </li>
        {/each}
      </ul>
    {/if}
  </section>
</div>
