<script lang="ts">
  import { app } from '../lib/app.svelte'

  // The tint comes from the shared callout helpers so a toast reads the same as
  // the inline notice for the same meaning in either theme.
  const tone: Record<string, string> = {
    info: 'callout-info',
    success: 'callout-success',
    error: 'callout-danger'
  }
</script>

<div class="pointer-events-none fixed inset-x-0 bottom-4 z-50 flex flex-col items-center gap-2 px-4">
  {#each app.toasts as toast (toast.id)}
    <button
      class="pointer-events-auto w-full max-w-md rounded-xl border px-4 py-3 text-left text-sm shadow-lg backdrop-blur {tone[
        toast.kind
      ] ?? tone.info}"
      onclick={() => app.dismiss(toast.id)}
    >
      {toast.message}
    </button>
  {/each}
</div>
