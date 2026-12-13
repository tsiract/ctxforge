<script lang="ts">
  import { api } from '../lib/api'
  import { app } from '../lib/app.svelte'
  import { router, navigate } from '../lib/router.svelte'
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
  let filter = $derived(new URLSearchParams(router.search).get('status') ?? '')

  let questions = $derived(filter ? data.questions.filter((q) => q.status === filter) : data.questions)

  const statuses: { value: string; label: string }[] = [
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

  function setFilter(value: string) {
    navigate('/questions' + (value ? `?status=${value}` : ''))
  }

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
    <div>
      <h1 class="text-2xl font-semibold">Questions remaining</h1>
      <p class="text-sm text-slate-400">
        The investigation raises these when it cannot infer something from the code. You supply the answer; the agent
        reads it back on its next session.
      </p>
    </div>
    <div class="flex flex-wrap items-center gap-2">
      <span class="chip">{data.open} open</span>
      <span class="chip">{data.questions.length} total</span>
      <button class="btn btn-ghost text-xs" onclick={load} disabled={loading}>Refresh</button>
    </div>
  </header>

  {#if data.dir}
    <div class="card flex flex-wrap items-center justify-between gap-3 p-4 text-sm">
      <span>
        Questions live in the project at <code class="rounded bg-slate-700/40 px-1">{data.dir}</code> — the same files the
        CLI and the skill use.
      </span>
    </div>
  {/if}

  <!-- Filters: state is in the URL, not hidden in globals. -->
  <section class="card flex flex-wrap items-center gap-2 p-4">
    <span class="text-xs font-semibold uppercase tracking-wide text-slate-400">Status</span>
    {#each statuses as s (s.value)}
      <button
        class="chip transition {filter === s.value ? 'border-brand-500 bg-brand-500/20' : 'hover:border-brand-500/50'}"
        onclick={() => setFilter(s.value)}
      >
        {s.label}
      </button>
    {/each}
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
          <li class="rounded-xl border border-slate-700/40 bg-slate-900/30 p-4">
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

            <div class="mt-3 space-y-2">
              <textarea
                class="field h-24 resize-y"
                bind:value={drafts[q.id]}
                placeholder="Your answer — add any context the investigation needs…"></textarea>
              <div class="flex flex-wrap items-center gap-2">
                <input class="field w-52" bind:value={respondents[q.id]} placeholder="Your name (optional)" />
                <button class="btn btn-primary text-xs" onclick={() => answer(q)} disabled={busy === q.id}>
                  {busy === q.id ? 'Saving…' : q.answer ? 'Update answer' : 'Record answer'}
                </button>
                {#if q.date}<span class="text-xs text-slate-400">
                    answered {q.date}{q.respondent ? ` · ${q.respondent}` : ''}
                  </span>{/if}
              </div>
            </div>
          </li>
        {/each}
      </ul>
    {/if}
  </section>
</div>
