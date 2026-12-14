<script lang="ts">
  import { Tabs as TabsPrimitive } from 'bits-ui'
  import { cn } from '$lib/utils'

  let { ref = $bindable(null), class: className, children, ...restProps }: TabsPrimitive.ListProps = $props()
</script>

<TabsPrimitive.List
  bind:ref
  class={cn(
    // A grid with equal columns gives every tab the width of the widest one, so
    // switching tabs never shifts or flickers the layout.
    'grid h-auto grid-flow-col auto-cols-fr gap-1 border-b border-border text-muted-foreground',
    className
  )}
  {...restProps}
>
  {@render children?.()}
</TabsPrimitive.List>
