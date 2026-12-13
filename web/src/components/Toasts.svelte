<script lang="ts">
  import { app } from '../lib/app.svelte'

  const tone: Record<string, string> = {
    info: 'border-brand-500/40 bg-brand-500/12',
    success: 'border-emerald-400/40 bg-emerald-400/12',
    error: 'border-rose-400/40 bg-rose-400/12'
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
