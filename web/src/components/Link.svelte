<script lang="ts">
  import { navigate } from '../lib/router.svelte'

  // `onclick` is destructured so a consumer-provided handler runs *in addition
  // to* the SPA navigation instead of replacing it (a spread `onclick` would
  // otherwise win and cause a full page reload).
  let {
    href,
    class: klass = '',
    children,
    onclick,
    ...rest
  }: {
    href: string
    class?: string
    onclick?: (event: MouseEvent) => void
    children?: import('svelte').Snippet
    [key: string]: unknown
  } = $props()

  function onClick(event: MouseEvent) {
    onclick?.(event)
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
