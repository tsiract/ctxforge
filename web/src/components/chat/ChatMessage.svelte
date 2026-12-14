<script lang="ts">
  // One message in a chat thread. The role drives the whole look: a user turn
  // is a right-aligned bubble, an assistant turn carries an avatar and renders
  // Markdown, and a system/activity line is a quiet inline note. An optional
  // `actions` snippet renders under the assistant body (Copy, Submit, …).
  import { renderMarkdown } from '$lib/markdown'
  import type { Snippet } from 'svelte'
  import type { ChatMessage } from './types'
  import Sparkles from '@lucide/svelte/icons/sparkles'

  let { message, actions }: { message: ChatMessage; actions?: Snippet<[ChatMessage]> } = $props()

  let html = $derived(message.markdown ? renderMarkdown(message.text) : '')
</script>

{#if message.role === 'system'}
  <div class="chat-system">
    <span>{message.text}</span>
  </div>
{:else if message.role === 'activity'}
  <div class="chat-activity">
    <span>›</span>
    <span class="min-w-0 flex-1 break-words">{message.text}</span>
  </div>
{:else if message.role === 'user'}
  <div class="chat-row chat-row-user">
    <div class="chat-bubble chat-bubble-user">
      <p class="whitespace-pre-wrap break-words">{message.text}</p>
    </div>
  </div>
{:else}
  <div class="chat-row">
    <div class="chat-avatar"><Sparkles class="size-4" /></div>
    <div class="chat-assistant">
      {#if message.meta}<div class="chat-meta">{message.meta}</div>{/if}
      {#if message.text}
        {#if message.markdown}
          <!-- eslint-disable-next-line svelte/no-at-html-tags -- renderMarkdown() escapes all HTML -->
          <article class="md">{@html html}</article>
        {:else}
          <pre class="chat-pre">{message.text}</pre>
        {/if}
      {:else if message.pending}
        <div class="chat-typing" aria-label="Working"><span></span><span></span><span></span></div>
      {/if}
      {#if actions && !message.pending}
        <div class="chat-actions">{@render actions(message)}</div>
      {/if}
    </div>
  </div>
{/if}
