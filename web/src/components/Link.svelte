<script lang="ts">
  import { navigate } from '../lib/router.svelte'

  let {
    href,
    class: klass = '',
    children,
    ...rest
  }: {
    href: string
    class?: string
    children?: import('svelte').Snippet
    [key: string]: unknown
  } = $props()

  function onClick(event: MouseEvent) {
    if (
      event.defaultPrevented ||
      event.button !== 0 ||
      event.metaKey ||
      event.ctrlKey ||
      event.shiftKey ||
      event.altKey
    )
      return
    event.preventDefault()
    navigate(href)
  }
</script>

<a {href} class={klass} onclick={onClick} {...rest}>{@render children?.()}</a>
