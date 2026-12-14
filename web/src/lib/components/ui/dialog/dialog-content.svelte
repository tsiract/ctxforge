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
  <!-- A flex wrapper centres the panel without a transform, so the enter
       animation (a scale) never fights a centring translate. -->
  <div class="fixed inset-0 z-50 flex items-center justify-center p-4">
    <DialogPrimitive.Overlay
      class={cn('absolute inset-0 bg-black/60 backdrop-blur-sm animate-dialog-overlay', overlayClass)}
    />
    <DialogPrimitive.Content
      class={cn(
        'relative z-10 grid w-full max-w-lg gap-4 rounded-xl border border-border bg-card p-6 text-card-foreground shadow-2xl animate-dialog-content',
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
  </div>
</DialogPrimitive.Portal>
