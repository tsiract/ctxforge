<script lang="ts" module>
  import { tv, type VariantProps } from 'tailwind-variants'

  // Neutral variants address the shadcn semantic tokens; `success`/`warn`
  // reuse the theme-aware `.chip-*` classes from app.css (they carry their own
  // dark-theme overrides), so the badge stays legible in both themes.
  export const badgeVariants = tv({
    base: 'inline-flex items-center gap-1 rounded-full border px-2.5 py-0.5 text-xs font-medium whitespace-nowrap',
    variants: {
      variant: {
        default: 'border-transparent bg-primary text-primary-foreground',
        secondary: 'border-transparent bg-secondary text-secondary-foreground',
        outline: 'border-border text-foreground',
        destructive: 'border-transparent bg-destructive text-destructive-foreground',
        success: 'chip-success',
        warn: 'chip-warn'
      }
    },
    defaultVariants: { variant: 'default' }
  })

  export type BadgeVariant = VariantProps<typeof badgeVariants>['variant']
</script>

<script lang="ts">
  import { cn } from '$lib/utils'
  import type { Snippet } from 'svelte'
  import type { HTMLAttributes } from 'svelte/elements'

  let {
    class: className,
    variant = 'default',
    children,
    ...restProps
  }: HTMLAttributes<HTMLSpanElement> & { variant?: BadgeVariant; children?: Snippet } = $props()
</script>

<span class={cn(badgeVariants({ variant }), className)} {...restProps}>
  {@render children?.()}
</span>
