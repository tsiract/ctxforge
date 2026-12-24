<script lang="ts">
  import { Dialog as DialogPrimitive } from 'bits-ui'
  import X from '@lucide/svelte/icons/x'
  import { cn } from '$lib/utils'
  import type { Snippet } from 'svelte'

  let {
    class: className,
    overlayClass,
    showCloseButton = true,
    children,
    ...restProps
  }: DialogPrimitive.ContentProps & {
    overlayClass?: string
    showCloseButton?: boolean
    children?: Snippet
  } = $props()
</script>

<DialogPrimitive.Portal>
  <DialogPrimitive.Overlay
    class={cn('fixed inset-0 z-50 bg-black/60 backdrop-blur-sm animate-dialog-overlay', overlayClass)}
  />
  <!--
    The panel is centred with the standalone `translate` property (see
    `.dialog-panel`) rather than a `transform`, so the enter animation's
    `transform: scale()` composes with the centring instead of clobbering it.
    Everything here is rendered only while the dialog is open: `Portal` is not
    presence-managed, so an unconditional wrapper would keep covering the page.
  -->
  <DialogPrimitive.Content
    class={cn(
      'dialog-panel fixed left-1/2 top-1/2 z-50 grid w-[calc(100%-2rem)] max-w-lg gap-4 rounded-xl border border-border bg-card p-6 text-card-foreground shadow-2xl animate-dialog-content',
      className
    )}
    {...restProps}
  >
    {@render children?.()}
    {#if showCloseButton}
      <DialogPrimitive.Close
        class="absolute right-4 top-4 rounded-sm opacity-70 transition-opacity hover:opacity-100 focus:outline-none focus-visible:ring-2 focus-visible:ring-ring"
      >
        <X class="size-4" />
        <span class="sr-only">Close</span>
      </DialogPrimitive.Close>
    {/if}
  </DialogPrimitive.Content>
</DialogPrimitive.Portal>
