<script lang="ts">
  // A small (i) affordance that reveals an explanation on hover/focus. Used in
  // place of inline helper paragraphs so a card stays scannable.
  import * as Tooltip from '$lib/components/ui/tooltip'
  import Info from '@lucide/svelte/icons/info'
  import { cn } from '$lib/utils'

  let { text, class: className }: { text: string; class?: string } = $props()
</script>

<Tooltip.Provider>
  <Tooltip.Root>
    <Tooltip.Trigger>
      {#snippet child({ props })}
        <button
          {...props}
          type="button"
          aria-label={text}
          class={cn(
            'inline-flex size-4 shrink-0 items-center justify-center rounded-full align-middle text-muted-foreground transition-colors hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none',
            className
          )}
        >
          <Info class="size-3.5" />
        </button>
      {/snippet}
    </Tooltip.Trigger>
    <Tooltip.Content>{text}</Tooltip.Content>
  </Tooltip.Root>
</Tooltip.Provider>
