<script lang="ts">
  // A searchable select. A growing set of options (the AI tools ctxforge
  // documents, the analysis pre-texts) must stay pickable without turning into
  // a wall of chips, so the control is one compact trigger that opens a
  // filterable list. It is a controlled input: the parent owns `value` and
  // reacts in `onchange`, which lets the tool selection stay in the URL.
  import { tick } from 'svelte'
  import { cn } from '$lib/utils'
  import ChevronsUpDown from '@lucide/svelte/icons/chevrons-up-down'
  import Search from '@lucide/svelte/icons/search'
  import Check from '@lucide/svelte/icons/check'

  type Option = { value: string; label: string; hint?: string }

  let {
    value = $bindable(''),
    options,
    placeholder = 'Select…',
    label = '',
    onchange,
    disabled = false,
    class: className
  }: {
    value?: string
    options: Option[]
    placeholder?: string
    label?: string
    onchange?: (value: string) => void
    disabled?: boolean
    class?: string
  } = $props()

  let open = $state(false)
  let query = $state('')
  let highlight = $state(0)
  let root = $state<HTMLElement | null>(null)
  let searchEl = $state<HTMLInputElement | null>(null)

  let selected = $derived(options.find((o) => o.value === value) ?? null)
  let filtered = $derived.by(() => {
    const q = query.trim().toLowerCase()
    if (!q) return options
    return options.filter((o) => o.label.toLowerCase().includes(q) || (o.hint ?? '').toLowerCase().includes(q))
  })

  function openMenu() {
    if (disabled) return
    open = true
    query = ''
    highlight = Math.max(
      0,
      filtered.findIndex((o) => o.value === value)
    )
    void tick().then(() => searchEl?.focus())
  }

  function choose(o: Option) {
    value = o.value
    open = false
    onchange?.(o.value)
  }

  function onkeydown(e: KeyboardEvent) {
    if (e.key === 'Escape') {
      open = false
      return
    }
    if (e.key === 'ArrowDown') {
      e.preventDefault()
      highlight = Math.min(highlight + 1, filtered.length - 1)
    } else if (e.key === 'ArrowUp') {
      e.preventDefault()
      highlight = Math.max(highlight - 1, 0)
    } else if (e.key === 'Enter') {
      e.preventDefault()
      const o = filtered[highlight]
      if (o) choose(o)
    }
  }

  // An outside click dismisses the menu. The listener is only attached while
  // open, so a closed select costs nothing.
  $effect(() => {
    if (!open) return
    const onDocPointer = (e: MouseEvent) => {
      if (root && !root.contains(e.target as Node)) open = false
    }
    document.addEventListener('mousedown', onDocPointer)
    return () => document.removeEventListener('mousedown', onDocPointer)
  })
</script>

<div class={cn('searchselect', className)} bind:this={root}>
  {#if label}<span class="sheet-label">{label}</span>{/if}
  <button
    type="button"
    class="searchselect-trigger"
    {disabled}
    aria-haspopup="listbox"
    aria-expanded={open}
    onclick={() => (open ? (open = false) : openMenu())}
    {onkeydown}
  >
    <span class={selected ? 'searchselect-value' : 'searchselect-placeholder'}>
      {selected?.label ?? placeholder}
    </span>
    <ChevronsUpDown class="size-4 shrink-0 opacity-60" />
  </button>

  {#if open}
    <div class="searchselect-panel">
      <div class="searchselect-search">
        <Search class="size-4 shrink-0 opacity-60" />
        <input
          bind:this={searchEl}
          bind:value={query}
          class="searchselect-input"
          placeholder="Search…"
          spellcheck="false"
          {onkeydown}
        />
      </div>
      <ul class="searchselect-list" role="listbox">
        {#if filtered.length === 0}
          <li class="searchselect-empty">No matches</li>
        {:else}
          {#each filtered as o, i (o.value)}
            <li>
              <button
                type="button"
                class="searchselect-option"
                class:active={i === highlight}
                role="option"
                aria-selected={o.value === value}
                onclick={() => choose(o)}
                onmouseenter={() => (highlight = i)}
              >
                <span class="min-w-0 flex-1">
                  <span class="block truncate">{o.label}</span>
                  {#if o.hint}<span class="block truncate text-xs text-slate-400">{o.hint}</span>{/if}
                </span>
                {#if o.value === value}<Check class="size-4 shrink-0 text-brand-500" />{/if}
              </button>
            </li>
          {/each}
        {/if}
      </ul>
    </div>
  {/if}
</div>
