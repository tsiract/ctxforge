<script lang="ts">
  // The composer at the bottom of a chat: a self-growing textarea with a send
  // button, exactly like ChatGPT/Claude/Trae. Enter sends, Shift+Enter adds a
  // newline. A `leading` snippet holds the page's config affordance (the button
  // that opens the sliding settings sheet) so both faces share one control.
  import type { Snippet } from 'svelte'
  import ArrowUp from '@lucide/svelte/icons/arrow-up'
  import LoaderCircle from '@lucide/svelte/icons/loader-circle'

  let {
    value = $bindable(''),
    placeholder = 'Send a message…',
    disabled = false,
    busy = false,
    hint = '',
    sendLabel = 'Send',
    leading,
    onsubmit
  }: {
    value?: string
    placeholder?: string
    disabled?: boolean
    busy?: boolean
    hint?: string
    sendLabel?: string
    leading?: Snippet
    onsubmit?: (text: string) => void
  } = $props()

  let ta = $state<HTMLTextAreaElement | null>(null)

  function submit() {
    if (disabled || busy) return
    const text = value.trim()
    if (!text) return
    onsubmit?.(text)
    value = ''
  }

  function onkeydown(e: KeyboardEvent) {
    if (e.key === 'Enter' && !e.shiftKey && !e.isComposing) {
      e.preventDefault()
      submit()
    }
  }

  // Grow the textarea with its content, capped so a long prompt cannot swallow
  // the thread.
  $effect(() => {
    if (!ta) return
    ta.style.height = 'auto'
    ta.style.height = `${Math.min(ta.scrollHeight, 200)}px`
    void value
  })
</script>

<div class="chat-composer">
  <div class="chat-composer-box">
    <textarea
      bind:this={ta}
      bind:value
      class="chat-input"
      {placeholder}
      disabled={disabled || busy}
      {onkeydown}
      rows="1"
      spellcheck="false"></textarea>
    <div class="chat-composer-bar">
      {#if leading}
        <div class="chat-composer-lead">{@render leading()}</div>
      {:else}
        <span></span>
      {/if}
      <button
        type="button"
        class="chat-send"
        onclick={submit}
        disabled={disabled || busy || !value.trim()}
        aria-label={sendLabel}
        title={sendLabel}
      >
        {#if busy}
          <LoaderCircle class="size-4 animate-spin" />
        {:else}
          <ArrowUp class="size-4" />
        {/if}
      </button>
    </div>
  </div>
  {#if hint}<p class="chat-composer-hint">{hint}</p>{/if}
</div>
