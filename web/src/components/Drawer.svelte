<script lang="ts">
  import type { Snippet } from 'svelte'

  // A right-side slide-over sheet used for row editors and confirmations, so the
  // admin tables never fall back to a centered modal or an inline block.
  let {
    open = false,
    title = '',
    subtitle = '',
    onclose,
    children,
    footer
  }: {
    open?: boolean
    title?: string
    subtitle?: string
    onclose?: () => void
    children?: Snippet
    footer?: Snippet
  } = $props()

  function onkeydown(e: KeyboardEvent) {
    if (e.key === 'Escape') onclose?.()
  }
</script>

<svelte:window {onkeydown} />

{#if open}
  <div class="fixed inset-0 z-50" role="dialog" aria-modal="true" aria-label={title}>
    <div class="drawer-backdrop absolute inset-0 bg-black/50" onclick={onclose} role="presentation"></div>
    <aside class="drawer-sheet absolute inset-y-0 right-0 flex w-full max-w-md flex-col">
      <header class="flex items-start justify-between gap-3 border-b p-5" style="border-color: var(--border)">
        <div class="min-w-0">
          <h2 class="text-lg font-semibold">{title}</h2>
          {#if subtitle}<p class="mt-0.5 text-xs text-slate-400">{subtitle}</p>{/if}
        </div>
        <button class="btn btn-ghost text-xs" onclick={onclose} aria-label="Close">✕</button>
      </header>
      <div class="flex-1 overflow-y-auto p-5">
        {@render children?.()}
      </div>
      {#if footer}
        <footer class="flex justify-end gap-2 border-t p-4" style="border-color: var(--border)">
          {@render footer()}
        </footer>
      {/if}
    </aside>
  </div>
{/if}
