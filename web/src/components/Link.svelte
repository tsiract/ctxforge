<script>
  import { navigate } from '../lib/router.svelte.js'

  let { href, class: klass = '', children, ...rest } = $props()

  function onClick(event) {
    if (event.defaultPrevented || event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return
    event.preventDefault()
    navigate(href)
  }
</script>

<a {href} class={klass} onclick={onClick} {...rest}>{@render children?.()}</a>
