<script lang="ts">
  // A scrollable chat thread. It fills its column and pins to the newest
  // message, so a streaming assistant turn stays in view as deltas arrive. An
  // `empty` snippet fills the space before the first message.
  import ChatMessage from './ChatMessage.svelte'
  import type { Snippet } from 'svelte'
  import type { ChatMessage as ChatMessageType } from './types'

  let {
    messages,
    actions,
    empty
  }: {
    messages: ChatMessageType[]
    actions?: Snippet<[ChatMessageType]>
    empty?: Snippet
  } = $props()

  let scroller = $state<HTMLElement | null>(null)

  // Pin to the bottom on every change — including each streamed delta, which
  // mutates the last message in place. `messages` is read so the effect tracks
  // it; the read of the last text keeps the effect live mid-stream.
  $effect(() => {
    const last = messages[messages.length - 1]
    void last?.text
    void messages.length
    if (scroller) scroller.scrollTop = scroller.scrollHeight
  })
</script>

<div class="chat-thread" bind:this={scroller}>
  {#if messages.length === 0 && empty}
    {@render empty()}
  {:else}
    {#each messages as message (message.id)}
      <ChatMessage {message} {actions} />
    {/each}
  {/if}
</div>
