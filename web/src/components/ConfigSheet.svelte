<script lang="ts">
  // A right-side sliding sheet, built on the project's Dialog primitive so it
  // shares the same focus trap, escape-to-close and scroll-lock as every other
  // modal. It exists so a page's configuration (tool, model, RAG, …) can live
  // out of the way of the primary chat surface.
  import * as Dialog from '$lib/components/ui/dialog'
  import X from '@lucide/svelte/icons/x'
  import type { Snippet } from 'svelte'

  let {
    open = $bindable(false),
    title,
    description,
    icon,
    children,
    footer,
    headerActions
  }: {
    open?: boolean
    title: string
    description?: string
    icon?: Snippet
    children: Snippet
    footer?: Snippet
    headerActions?: Snippet
  } = $props()
</script>

<Dialog.Root bind:open>
  <Dialog.Content class="sheet" showCloseButton={false}>
    <header class="sheet-head">
      {#if icon}<span class="sheet-icon">{@render icon()}</span>{/if}
      <div class="min-w-0 flex-1">
        <Dialog.Title class="sheet-title">{title}</Dialog.Title>
        {#if description}<Dialog.Description class="sheet-sub">{description}</Dialog.Description>{/if}
      </div>
      {#if headerActions}{@render headerActions()}{/if}
      <Dialog.Close class="sheet-x" aria-label="Close">
        <X class="size-4" />
      </Dialog.Close>
    </header>
    <div class="sheet-body">{@render children()}</div>
    {#if footer}<footer class="sheet-foot">{@render footer()}</footer>{/if}
  </Dialog.Content>
</Dialog.Root>
