<script lang="ts">
  import { router, navigate } from '../router.svelte'
  import { SvelteURLSearchParams } from 'svelte/reactivity'

  // One source of truth for every filter that lives in the URL. A caller passes
  // the query `param` it owns, the route `base` to re-navigate to, and the
  // `options` to render; selecting an option rewrites just that param in the
  // current query, so the view stays linkable and survives a hard refresh. The
  // empty value clears the param. This replaces the hand-rolled chip groups
  // that used to be copy-pasted into each route.
  type Option = { value: string; label: string }

  let {
    param,
    base,
    label = '',
    options,
    active,
    clearParams = []
  }: {
    param: string
    base: string
    label?: string
    options: Option[]
    // When set, this overrides the URL value for the "current" highlight (a
    // route whose active item is not literally the param, e.g. Skills).
    active?: string
    // Extra params to drop when the selection changes (e.g. a stale `?file=`).
    clearParams?: string[]
  } = $props()

  let current = $derived(active ?? new SvelteURLSearchParams(router.search).get(param) ?? '')

  function select(value: string) {
    const p = new SvelteURLSearchParams(router.search)
    // Compare against the value actually in the URL, not the highlight: a route
    // may highlight a default (e.g. Skills' detected tool) that is not yet a
    // query param, and the first click must still record it in the URL.
    if (value === (p.get(param) ?? '')) return
    if (value) p.set(param, value)
    else p.delete(param)
    for (const extra of clearParams) p.delete(extra)
    const qs = p.toString()
    navigate(base + (qs ? `?${qs}` : ''))
  }
</script>

<div class="flex flex-wrap items-center gap-2">
  {#if label}<span class="text-xs font-semibold uppercase tracking-wide text-slate-400">{label}</span>{/if}
  {#each options as o (o.value)}
    <button
      type="button"
      class="chip cursor-pointer transition {current === o.value
        ? 'border-brand-500 bg-brand-500/20'
        : 'hover:border-brand-500/50'}"
      aria-pressed={current === o.value}
      onclick={() => select(o.value)}
    >
      {o.label}
    </button>
  {/each}
</div>
