<script lang="ts">
  import { api } from '../lib/api'
  import { app } from '../lib/app.svelte'
  import Drawer from '../components/Drawer.svelte'
  import type { Integrations } from '../lib/types'

  type Provider = 'jira' | 'confluence'

  let cfg = $state<Integrations>({
    jira: { baseUrl: '', email: '', token: '', hasToken: false, scopeId: 'default', scopeRoles: '' },
    confluence: { baseUrl: '', email: '', token: '', hasToken: false, scopeId: 'default', scopeRoles: '' }
  })
  let loading = $state(true)
  let saving = $state(false)
  let busy = $state(false)

  // Row editor is a right-side drawer sheet, like every other admin table here.
  let editing = $state<Provider | null>(null)
  let draft = $state<Integrations['jira'] | null>(null)
  let importId = $state('')

  async function load() {
    loading = true
    try {
      cfg = await api.integrations()
    } catch (e) {
      app.toast((e as Error).message, 'error')
    } finally {
      loading = false
    }
  }
  void load()

  function edit(p: Provider) {
    editing = p
    draft = { ...cfg[p] }
    importId = ''
  }

  function close() {
    editing = null
    draft = null
  }

  async function save() {
    if (!editing || !draft) return
    saving = true
    try {
      const next = structuredClone(cfg)
      next[editing] = { ...draft }
      cfg = await api.saveIntegrations(next)
      app.toast(`${editing === 'jira' ? 'Jira' : 'Confluence'} settings saved locally`, 'success')
      close()
    } catch (e) {
      app.toast((e as Error).message, 'error')
    } finally {
      saving = false
    }
  }

  function rolesToArray(csv: string) {
    return csv
      .split(',')
      .map((r) => r.trim())
      .filter(Boolean)
  }

  async function doImport() {
    if (!editing || !draft || !importId.trim()) return
    busy = true
    try {
      const scope = { id: draft.scopeId, roles: rolesToArray(draft.scopeRoles) }
      const res = (editing === 'jira'
        ? await api.importJira({ key: importId.trim(), scope })
        : await api.importConfluence({ id: importId.trim(), scope })) as { id?: string }
      app.toast(`Indexed ${res.id ?? importId.trim()}`, 'success')
      importId = ''
    } catch (e) {
      app.toast((e as Error).message, 'error')
    } finally {
      busy = false
    }
  }

  const providers: { id: Provider; label: string }[] = [
    { id: 'jira', label: 'Jira' },
    { id: 'confluence', label: 'Confluence' }
  ]

  function label(p: Provider): string {
    return p === 'jira' ? 'Jira' : 'Confluence'
  }
</script>

<div class="space-y-6">
  <header>
    <h1 class="text-2xl font-semibold">Integrations</h1>
    <p class="text-sm text-slate-400">Connect Jira and Confluence. Credentials stay on this machine.</p>
  </header>

  <section class="card overflow-hidden">
    <div class="border-b p-5" style="border-color: var(--border)">
      <h2 class="font-semibold">Tracker connections</h2>
      <p class="text-sm text-slate-400">One row per service. Edit a row to set its credentials or import an item.</p>
    </div>

    {#if loading}
      <p class="p-5 text-sm text-slate-400">Loading…</p>
    {:else}
      <div class="overflow-x-auto">
        <table class="admin-table">
          <thead>
            <tr>
              <th>Service</th>
              <th>Base URL</th>
              <th>Account</th>
              <th>Token</th>
              <th>Scope</th>
              <th class="text-right">Actions</th>
            </tr>
          </thead>
          <tbody>
            {#each providers as p (p.id)}
              <tr>
                <td class="font-medium">{p.label}</td>
                <td class="text-slate-300">{cfg[p.id].baseUrl || '—'}</td>
                <td class="text-slate-300">{cfg[p.id].email || '—'}</td>
                <td>
                  {#if cfg[p.id].hasToken}
                    <span class="chip chip-success">stored</span>
                  {:else}
                    <span class="chip">not set</span>
                  {/if}
                </td>
                <td class="text-xs text-slate-400">
                  {cfg[p.id].scopeId || 'default'}{cfg[p.id].scopeRoles ? ` · ${cfg[p.id].scopeRoles}` : ''}
                </td>
                <td>
                  <div class="flex justify-end gap-2">
                    <button class="btn btn-ghost text-xs" onclick={() => edit(p.id)}>Edit</button>
                  </div>
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
      <p class="border-t px-5 py-4 text-xs text-slate-500" style="border-color: var(--border)">
        Secrets are stored in the local SQLite database under <code>.ai-context/</code> and are never sent to third
        parties by Context Forge itself.
      </p>
    {/if}
  </section>
</div>

<Drawer
  open={editing !== null}
  title={editing ? `${label(editing)} connection` : ''}
  subtitle="Credentials are stored locally only."
  onclose={close}
>
  {#if draft}
    <form
      class="space-y-4"
      onsubmit={(e) => {
        e.preventDefault()
        void save()
      }}
    >
      <label class="block space-y-1">
        <span class="text-xs uppercase tracking-wide text-slate-400">Base URL</span>
        <input class="field" bind:value={draft.baseUrl} placeholder="https://your-domain.atlassian.net" />
      </label>
      <label class="block space-y-1">
        <span class="text-xs uppercase tracking-wide text-slate-400">Email</span>
        <input class="field" bind:value={draft.email} placeholder="you@company.com" />
      </label>
      <label class="block space-y-1">
        <span class="text-xs uppercase tracking-wide text-slate-400">
          API token {draft.hasToken ? '(stored — leave blank to keep)' : ''}
        </span>
        <input class="field" type="password" bind:value={draft.token} placeholder="••••••••" />
      </label>
      <div class="grid grid-cols-2 gap-3">
        <label class="block space-y-1">
          <span class="text-xs uppercase tracking-wide text-slate-400">Scope id</span>
          <input class="field" bind:value={draft.scopeId} placeholder="default" />
        </label>
        <label class="block space-y-1">
          <span class="text-xs uppercase tracking-wide text-slate-400">Roles</span>
          <input class="field" bind:value={draft.scopeRoles} placeholder="reader,writer" />
        </label>
      </div>

      <div class="space-y-2 border-t pt-4" style="border-color: var(--border)">
        <span class="text-xs uppercase tracking-wide text-slate-400">Import one item</span>
        <div class="flex gap-2">
          <input
            class="field"
            bind:value={importId}
            placeholder={editing === 'jira' ? 'PROJ-123' : 'Page id'}
            onkeydown={(e) => e.key === 'Enter' && (e.preventDefault(), doImport())}
          />
          <button class="btn btn-ghost whitespace-nowrap" onclick={doImport} disabled={busy || !importId.trim()} type="button">
            {busy ? 'Importing…' : 'Import'}
          </button>
        </div>
        <p class="text-xs text-slate-500">Import uses the credentials currently saved for this service.</p>
      </div>
    </form>
  {/if}
  {#snippet footer()}
    <button class="btn btn-ghost" onclick={close}>Cancel</button>
    <button class="btn btn-primary" onclick={save} disabled={saving}>{saving ? 'Saving…' : 'Save connection'}</button>
  {/snippet}
</Drawer>
