<script lang="ts">
  import { api } from '../lib/api'
  import { app } from '../lib/app.svelte'

  let pin = $state('')
  let busy = $state(false)
  let error = $state('')

  async function submit(event: Event) {
    event.preventDefault()
    if (!pin) return
    busy = true
    error = ''
    try {
      await api.unlock(pin)
      app.authenticated = true
      app.toast('Unlocked', 'success')
    } catch (e) {
      error = (e as Error).message
    } finally {
      busy = false
    }
  }
</script>

<div class="flex min-h-full items-center justify-center p-6">
  <form class="card w-full max-w-sm space-y-5 p-7" onsubmit={submit}>
    <div class="space-y-1 text-center">
      <div class="mx-auto grid h-12 w-12 place-items-center rounded-2xl bg-brand-500/20 text-2xl">🔒</div>
      <h1 class="text-xl font-semibold">Session locked</h1>
      <p class="text-sm text-slate-400">
        You exposed this server beyond localhost. Enter the UI PIN you set in
        <code class="text-brand-400">ctxforge.env</code> or typed when
        <code class="text-brand-400">ctxforge serve</code> started.
      </p>
    </div>
    <!-- svelte-ignore a11y_autofocus -->
    <input
      class="field text-center text-lg tracking-[0.4em]"
      type="password"
      inputmode="numeric"
      autocomplete="one-time-code"
      placeholder="••••••"
      bind:value={pin}
      autofocus
    />
    {#if error}<p class="text-center text-sm text-rose-400">{error}</p>{/if}
    <button class="btn btn-primary w-full justify-center" disabled={busy || !pin}>
      {busy ? 'Checking…' : 'Unlock'}
    </button>
  </form>
</div>
