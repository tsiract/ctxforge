<script lang="ts">
  import { Tooltip as TooltipPrimitive } from 'bits-ui'
  import { cn } from '$lib/utils'

  let {
    ref = $bindable(null),
    class: className,
    sideOffset = 6,
    ...restProps
  }: TooltipPrimitive.ContentProps = $props()
</script>

<!-- Rendered in a portal so a tooltip is never clipped by an ancestor's
     `overflow: hidden/auto` (e.g. the scrollable sidebar). -->
<TooltipPrimitive.Portal>
  <TooltipPrimitive.Content
    bind:ref
    {sideOffset}
    class={cn(
      'z-50 max-w-xs overflow-hidden rounded-md border border-brand-500 bg-brand-500 px-2.5 py-1.5 text-xs font-medium text-white shadow-md animate-tooltip',
      className
    )}
    {...restProps}
  />
</TooltipPrimitive.Portal>
