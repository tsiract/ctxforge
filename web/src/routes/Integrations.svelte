<script lang="ts">
  import { api } from '../lib/api'
  import { app } from '../lib/app.svelte'
  import type { Integrations, IntegrationView, TrackerKind } from '../lib/types'

  type FieldKey = 'baseUrl' | 'email' | 'token'

  interface Field {
    key: FieldKey
    label: string
    placeholder: string
    password?: boolean
  }

  // Tracker describes one connector's form. The set mirrors internal/rag/tickets.go
  // (and the server's integrationKinds), so the UI never invents a tracker the
  // engine cannot import from.
  interface Tracker {
    id: TrackerKind
    name: string
    monogram: string
    hint: string
    fields: Field[]
    refField: 'key' | 'id'
    refPlaceholder: string
    importLabel: string
  }

  const TRACKERS: Tracker[] = [
    {
      id: 'jira',
      name: 'Jira',
      monogram: 'JI',
      hint: 'Issues, epics and sub-tasks',
      fields: [
        { key: 'baseUrl', label: 'Base URL', placeholder: 'https://your-domain.atlassian.net' },
        { key: 'email', label: 'Email', placeholder: 'you@company.com' },
        { key: 'token', label: 'API token', placeholder: '••••••••', password: true }
      ],
      refField: 'key',
      refPlaceholder: 'PROJ-123',
      importLabel: 'Import issue'
    },
    {
      id: 'confluence',
      name: 'Confluence',
      monogram: 'CF',
      hint: 'Pages and spaces',
      fields: [
        { key: 'baseUrl', label: 'Base URL', placeholder: 'https://your-domain.atlassian.net' },
        { key: 'email', label: 'Email', placeholder: 'you@company.com' },
        { key: 'token', label: 'API token', placeholder: '••••••••', password: true }
      ],
      refField: 'id',
      refPlaceholder: 'Page id',
      importLabel: 'Import page'
    },
    {
      id: 'github',
      name: 'GitHub',
      monogram: 'GH',
      hint: 'Issues and sub-issues',
      fields: [
        { key: 'baseUrl', label: 'API base URL (optional)', placeholder: 'https://api.github.com' },
        { key: 'token', label: 'Personal access token', placeholder: '••••••••', password: true }
      ],
      refField: 'key',
      refPlaceholder: 'owner/repo#42',
      importLabel: 'Import issue'
    },
    {
      id: 'gitlab',
      name: 'GitLab',
      monogram: 'GL',
      hint: 'Issues and epics',
      fields: [
        { key: 'baseUrl', label: 'Base URL (optional)', placeholder: 'https://gitlab.com' },
        { key: 'token', label: 'Personal access token', placeholder: '••••••••', password: true }
      ],
      refField: 'key',
      refPlaceholder: 'group/project#7',
      importLabel: 'Import issue'
    },
    {
      id: 'trello',
      name: 'Trello',
      monogram: 'TR',
      hint: 'Cards and boards',
      fields: [
        { key: 'baseUrl', label: 'API base URL (optional)', placeholder: 'https://api.trello.com' },
        { key: 'email', label: 'API key', placeholder: 'your Trello API key' },
        { key: 'token', label: 'Token', placeholder: '••••••••', password: true }
      ],
      refField: 'id',
      refPlaceholder: 'Card id',
      importLabel: 'Import card'
    }
  ]

  function blank(): IntegrationView {
    return { baseUrl: '', email: '', token: '', hasToken: false, scopeId: 'default', scopeRoles: '' }
  }
  function blankAll(): Integrations {
    return { jira: blank(), confluence: blank(), github: blank(), gitlab: blank(), trello: blank() }
  }

  let cfg = $state<Integrations>(blankAll())
  let refs = $state<Record<string, string>>({})
  let loading = $state(true)
  let saving = $state<TrackerKind | ''>('')
  let verifying = $state<TrackerKind | ''>('')
  let importing = $state<TrackerKind | ''>('')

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

  // The server saves every tracker in one request, so the payload carries all
  // five: a partial body would blank the trackers it omits.
  function payload(): Integrations {
    const out = blankAll()
    for (const t of TRACKERS) {
      const v = cfg[t.id]
      out[t.id] = {
        baseUrl: v.baseUrl,
        email: v.email,
        token: v.token,
        hasToken: v.hasToken,
        scopeId: v.scopeId,
        scopeRoles: v.scopeRoles
      }
    }
    return out
  }

  function rolesToArray(csv: string) {
    return csv
      .split(',')
      .map((r) => r.trim())
      .filter(Boolean)
  }

  async function save(id: TrackerKind) {
    saving = id
    try {
      await api.saveIntegrations(payload())
      app.toast(`${nameOf(id)} settings saved locally`, 'success')
      await load()
    } catch (e) {
      app.toast((e as Error).message, 'error')
    } finally {
      saving = ''
    }
  }

  async function verify(id: TrackerKind) {
    verifying = id
    try {
      await api.verifyIntegration(id)
      app.toast(`${nameOf(id)} credentials accepted`, 'success')
    } catch (e) {
      app.toast((e as Error).message, 'error')
    } finally {
      verifying = ''
    }
  }

  async function runImport(t: Tracker) {
    const ref = (refs[t.id] ?? '').trim()
    if (!ref) return
    importing = t.id
    try {
      const v = cfg[t.id]
      const body = t.refField === 'key' ? { key: ref } : { id: ref }
      const res = (await api.importFrom(t.id, {
        ...body,
        scope: { id: v.scopeId, roles: rolesToArray(v.scopeRoles) }
      })) as { id?: string }
      app.toast(`Indexed ${res?.id ?? ref}`, 'success')
      refs[t.id] = ''
    } catch (e) {
      app.toast((e as Error).message, 'error')
    } finally {
      importing = ''
    }
  }

  function nameOf(id: TrackerKind): string {
    return TRACKERS.find((t) => t.id === id)?.name ?? id
  }
</script>

<div class="space-y-6">
  <header>
    <h1 class="text-2xl font-semibold">Integrations</h1>
    <p class="text-sm text-slate-400">
      Connect your trackers — Jira, Confluence, GitHub, GitLab and Trello. Credentials stay on this machine.
    </p>
  </header>

  {#if loading}
    <div class="card p-6 text-slate-400">Loading…</div>
  {:else}
    <div class="grid gap-4 md:grid-cols-2 xl:grid-cols-3">
      {#each TRACKERS as t (t.id)}
        <section class="card space-y-4 p-5">
          <div class="flex items-center gap-3">
            <span class="grid h-10 w-10 place-items-center rounded-xl bg-brand-500/20 text-xs font-semibold">
              {t.monogram}
            </span>
            <div>
              <h2 class="font-semibold">{t.name}</h2>
              <p class="text-xs text-slate-400">
                {cfg[t.id].hasToken ? 'credentials stored' : 'not configured'} · {t.hint}
              </p>
            </div>
          </div>

          {#each t.fields as f (f.key)}
            <label class="block space-y-1">
              <span class="text-xs uppercase tracking-wide text-slate-400">
                {f.label}{f.password && cfg[t.id].hasToken ? ' (stored — leave blank to keep)' : ''}
              </span>
              <input
                class="field"
                type={f.password ? 'password' : 'text'}
                bind:value={cfg[t.id][f.key]}
                placeholder={f.placeholder}
              />
            </label>
          {/each}

          <div class="grid grid-cols-2 gap-3">
            <input class="field" bind:value={cfg[t.id].scopeId} placeholder="scope id" />
            <input class="field" bind:value={cfg[t.id].scopeRoles} placeholder="roles" />
          </div>

          <div class="flex gap-2">
            <button class="btn btn-primary" onclick={() => save(t.id)} disabled={saving === t.id}>
              {saving === t.id ? 'Saving…' : `Save ${t.name}`}
            </button>
            <button class="btn btn-ghost" onclick={() => verify(t.id)} disabled={verifying === t.id}>
              {verifying === t.id ? 'Checking…' : 'Verify'}
            </button>
          </div>

          <div class="border-t border-slate-700/40 pt-4">
            <div class="flex gap-2">
              <input
                class="field"
                bind:value={refs[t.id]}
                placeholder={t.refPlaceholder}
                onkeydown={(e) => e.key === 'Enter' && runImport(t)}
              />
              <button
                class="btn btn-ghost whitespace-nowrap"
                onclick={() => runImport(t)}
                disabled={importing === t.id || !(refs[t.id] ?? '').trim()}
              >
                {importing === t.id ? 'Importing…' : t.importLabel}
              </button>
            </div>
          </div>
        </section>
      {/each}
    </div>
    <p class="text-xs text-slate-500">
      Secrets are stored in the local SQLite database under <code>.ai-context/</code> and are never sent to third parties
      by Context Forge itself.
    </p>
  {/if}
</div>
