<script lang="ts">
  import { api } from '../lib/api'
  import { app } from '../lib/app.svelte'
  import type { Integrations } from '../lib/types'

  let cfg = $state<Integrations>({
    jira: { baseUrl: '', email: '', token: '', hasToken: false, scopeId: 'default', scopeRoles: '' },
    confluence: { baseUrl: '', email: '', token: '', hasToken: false, scopeId: 'default', scopeRoles: '' }
  })
  let loading = $state(true)
  let saving = $state('')

  let jiraKey = $state('')
  let confId = $state('')
  let busy = $state('')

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

  function payload() {
    return {
      jira: {
        baseUrl: cfg.jira.baseUrl,
        email: cfg.jira.email,
        token: cfg.jira.token,
        scopeId: cfg.jira.scopeId,
        scopeRoles: cfg.jira.scopeRoles
      },
      confluence: {
        baseUrl: cfg.confluence.baseUrl,
        email: cfg.confluence.email,
        token: cfg.confluence.token,
        scopeId: cfg.confluence.scopeId,
        scopeRoles: cfg.confluence.scopeRoles
      }
    }
  }

  async function save(kind: string) {
    saving = kind
    try {
      await api.saveIntegrations(payload() as Integrations)
      app.toast(`${kind} settings saved locally`, 'success')
      await load()
    } catch (e) {
      app.toast((e as Error).message, 'error')
    } finally {
      saving = ''
    }
  }

  function rolesToArray(csv: string) {
    return csv
      .split(',')
      .map((r) => r.trim())
      .filter(Boolean)
  }

  async function importJira() {
    if (!jiraKey.trim()) return
    busy = 'jira'
    try {
      const res = (await api.importJira({
        key: jiraKey.trim(),
        scope: { id: cfg.jira.scopeId, roles: rolesToArray(cfg.jira.scopeRoles) }
      })) as { id?: string }
      app.toast(`Indexed ${res.id}`, 'success')
      jiraKey = ''
    } catch (e) {
      app.toast((e as Error).message, 'error')
    } finally {
      busy = ''
    }
  }

  async function importConfluence() {
    if (!confId.trim()) return
    busy = 'confluence'
    try {
      const res = (await api.importConfluence({
        id: confId.trim(),
        scope: { id: cfg.confluence.scopeId, roles: rolesToArray(cfg.confluence.scopeRoles) }
      })) as { id?: string }
      app.toast(`Indexed ${res.id}`, 'success')
      confId = ''
    } catch (e) {
      app.toast((e as Error).message, 'error')
    } finally {
      busy = ''
    }
  }
</script>

<div class="space-y-6">
  <header>
    <h1 class="text-2xl font-semibold">Integrations</h1>
    <p class="text-sm text-slate-400">Connect Jira and Confluence. Credentials stay on this machine.</p>
  </header>

  {#if loading}
    <div class="card p-6 text-slate-400">Loading…</div>
  {:else}
    <div class="grid gap-4 lg:grid-cols-2">
      <!-- Jira -->
      <section class="card space-y-4 p-5">
        <div class="flex items-center gap-3">
          <span class="grid h-10 w-10 place-items-center rounded-xl bg-brand-500/20 text-lg">◆</span>
          <div>
            <h2 class="font-semibold">Jira</h2>
            <p class="text-xs text-slate-400">{cfg.jira.hasToken ? 'token stored' : 'not configured'}</p>
          </div>
        </div>
        <label class="block space-y-1">
          <span class="text-xs uppercase tracking-wide text-slate-400">Base URL</span>
          <input class="field" bind:value={cfg.jira.baseUrl} placeholder="https://your-domain.atlassian.net" />
        </label>
        <label class="block space-y-1">
          <span class="text-xs uppercase tracking-wide text-slate-400">Email</span>
          <input class="field" bind:value={cfg.jira.email} placeholder="you@company.com" />
        </label>
        <label class="block space-y-1">
          <span class="text-xs uppercase tracking-wide text-slate-400">
            API token {cfg.jira.hasToken ? '(stored — leave blank to keep)' : ''}
          </span>
          <input class="field" type="password" bind:value={cfg.jira.token} placeholder="••••••••" />
        </label>
        <div class="grid grid-cols-2 gap-3">
          <input class="field" bind:value={cfg.jira.scopeId} placeholder="scope id" />
          <input class="field" bind:value={cfg.jira.scopeRoles} placeholder="roles" />
        </div>
        <button class="btn btn-primary" onclick={() => save('Jira')} disabled={saving === 'Jira'}>
          {saving === 'Jira' ? 'Saving…' : 'Save Jira'}
        </button>
        <div class="border-t border-slate-700/40 pt-4">
          <div class="flex gap-2">
            <input
              class="field"
              bind:value={jiraKey}
              placeholder="PROJ-123"
              onkeydown={(e) => e.key === 'Enter' && importJira()}
            />
            <button
              class="btn btn-ghost whitespace-nowrap"
              onclick={importJira}
              disabled={busy === 'jira' || !jiraKey.trim()}
            >
              {busy === 'jira' ? 'Importing…' : 'Import issue'}
            </button>
          </div>
        </div>
      </section>

      <!-- Confluence -->
      <section class="card space-y-4 p-5">
        <div class="flex items-center gap-3">
          <span class="grid h-10 w-10 place-items-center rounded-xl bg-accent-400/20 text-lg">◇</span>
          <div>
            <h2 class="font-semibold">Confluence</h2>
            <p class="text-xs text-slate-400">{cfg.confluence.hasToken ? 'token stored' : 'not configured'}</p>
          </div>
        </div>
        <label class="block space-y-1">
          <span class="text-xs uppercase tracking-wide text-slate-400">Base URL</span>
          <input class="field" bind:value={cfg.confluence.baseUrl} placeholder="https://your-domain.atlassian.net" />
        </label>
        <label class="block space-y-1">
          <span class="text-xs uppercase tracking-wide text-slate-400">Email</span>
          <input class="field" bind:value={cfg.confluence.email} placeholder="you@company.com" />
        </label>
        <label class="block space-y-1">
          <span class="text-xs uppercase tracking-wide text-slate-400">
            API token {cfg.confluence.hasToken ? '(stored — leave blank to keep)' : ''}
          </span>
          <input class="field" type="password" bind:value={cfg.confluence.token} placeholder="••••••••" />
        </label>
        <div class="grid grid-cols-2 gap-3">
          <input class="field" bind:value={cfg.confluence.scopeId} placeholder="scope id" />
          <input class="field" bind:value={cfg.confluence.scopeRoles} placeholder="roles" />
        </div>
        <button class="btn btn-primary" onclick={() => save('Confluence')} disabled={saving === 'Confluence'}>
          {saving === 'Confluence' ? 'Saving…' : 'Save Confluence'}
        </button>
        <div class="border-t border-slate-700/40 pt-4">
          <div class="flex gap-2">
            <input
              class="field"
              bind:value={confId}
              placeholder="Page id"
              onkeydown={(e) => e.key === 'Enter' && importConfluence()}
            />
            <button
              class="btn btn-ghost whitespace-nowrap"
              onclick={importConfluence}
              disabled={busy === 'confluence' || !confId.trim()}
            >
              {busy === 'confluence' ? 'Importing…' : 'Import page'}
            </button>
          </div>
        </div>
      </section>
    </div>
    <p class="text-xs text-slate-500">
      Secrets are stored in the local SQLite database under <code>.ai-context/</code> and are never sent to third parties
      by Context Forge itself.
    </p>
  {/if}
</div>
