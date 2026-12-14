// Thin JSON client for the ctxforge server. Every request is same-origin;
// the server issues a short-lived session cookie after the PIN check.
import { app } from './app.svelte'
import type {
  AddTextRequest,
  AnalyzeRequest,
  DocumentInfo,
  Event,
  EventFilters,
  EventInput,
  EventsResponse,
  Facts,
  Hit,
  ImportRequest,
  Integrations,
  InventoryEntry,
  InventoryUpsert,
  InventoryView,
  Models,
  N8nAddRequest,
  N8nView,
  OkResponse,
  Progress,
  PromptSubmit,
  PromptView,
  QueryRequest,
  Question,
  QuestionsResponse,
  RewriteMutation,
  RewriteReopenInput,
  RewriteTicketInput,
  RewriteTicketResult,
  RewriteView,
  SessionInfo,
  Settings,
  SetupStatus,
  SkillFile,
  SkillsView,
  TrackerKind
} from './types'

const JSON_HEADERS: HeadersInit = { 'Content-Type': 'application/json' }

/** An Error carrying the HTTP status of the failed request. */
export class ApiError extends Error {
  status: number

  constructor(message: string, status: number) {
    super(message)
    this.name = 'ApiError'
    this.status = status
  }
}

// Reads are memoized per view: a page that renders twice reuses the loaded data
// instead of refetching, but any write clears the memo so a reload after a write
// is never stale. The map lives only in memory, so a browser refresh starts
// empty, and a history move (back/forward) empties it too (see router.svelte.ts)
// so navigating back always re-requests and re-renders from the server.
const readCache = new Map<string, Promise<unknown>>()

/** Drop every memoized read. Called after a write and on a history move. */
export function clearRequestCache(): void {
  readCache.clear()
}

async function request<T = unknown>(path: string, options: RequestInit = {}): Promise<T> {
  const method = (options.method ?? 'GET').toUpperCase()
  if (method === 'GET' && readCache.has(path)) return readCache.get(path) as Promise<T>

  const run = (async (): Promise<T> => {
    // Every request belongs to the current view; it carries the view's abort
    // signal and keeps the header loading bar up until it settles.
    app.loading++
    try {
      // A view change cancels the reads of the view it replaced. A GET is
      // idempotent, so re-issue it once against the new view's signal: a caller
      // that is still mounted then still resolves, instead of waiting forever on
      // a promise that can no longer settle. If it aborts again the view is truly
      // gone, so hand back a promise that never settles (no spurious error).
      for (let attempt = 0; ; attempt++) {
        let res: Response
        try {
          res = await fetch(path, { credentials: 'same-origin', signal: app.signal, ...options })
        } catch (e) {
          if ((e as Error)?.name !== 'AbortError') throw e
          // A GET re-issued against the new view's signal keeps its memo (the
          // promise now settles). A write or a read that gives up must not be
          // remembered, or a later visit would await a promise that never
          // resolves.
          if (method === 'GET' && attempt === 0 && !app.signal.aborted) continue
          readCache.delete(path)
          return new Promise<never>(() => {})
        }
        const text = await res.text()
        let body: unknown = null
        if (text) {
          try {
            body = JSON.parse(text)
          } catch {
            body = text
          }
        }
        if (!res.ok) {
          const message =
            body && typeof body === 'object' && 'error' in body ? String(body.error) : `Request failed (${res.status})`
          throw new ApiError(message, res.status)
        }
        return body as T
      }
    } finally {
      app.loading = Math.max(0, app.loading - 1)
    }
  })()

  if (method === 'GET') {
    readCache.set(path, run)
    // A read that fails or is cancelled must not be remembered.
    void run.catch(() => readCache.delete(path))
  } else {
    // A write invalidates every memoized read, so the next load is fresh.
    void run.then(() => clearRequestCache()).catch(() => {})
  }
  return run
}

export const api = {
  session: () => request<SessionInfo>('/api/session'),
  unlock: (pin: string) =>
    request<OkResponse>('/api/session', { method: 'POST', headers: JSON_HEADERS, body: JSON.stringify({ pin }) }),
  logout: () => request<OkResponse>('/api/session/logout', { method: 'POST' }),

  facts: () => request<Facts>('/api/facts'),

  // Project initialization. `ctxforge init` and the dashboard banner both drive
  // the same server-side setup, so a UI-initialized project is indistinguishable
  // from a terminal-initialized one.
  setupStatus: () => request<SetupStatus>('/api/setup'),
  initialize: (agent?: string) =>
    request<SetupStatus>('/api/setup', {
      method: 'POST',
      headers: JSON_HEADERS,
      body: JSON.stringify({ agent: agent ?? '' })
    }),

  settings: () => request<Settings>('/api/settings'),
  // `ocrCloudKey` is a write-only secret, so it is not part of Settings; an
  // empty value keeps the stored one and it is never echoed back.
  saveSettings: (s: Partial<Settings> & { ocrCloudKey?: string }) =>
    request<Settings>('/api/settings', { method: 'POST', headers: JSON_HEADERS, body: JSON.stringify(s) }),

  documents: () => request<DocumentInfo[]>('/api/knowledge/documents'),
  deleteDocument: (id: string) =>
    request<OkResponse>(`/api/knowledge/documents/${encodeURIComponent(id)}`, { method: 'DELETE' }),
  addText: (payload: AddTextRequest) =>
    request<DocumentInfo>('/api/knowledge/text', {
      method: 'POST',
      headers: JSON_HEADERS,
      body: JSON.stringify(payload)
    }),
  query: (payload: QueryRequest) =>
    request<Hit[]>('/api/knowledge/query', { method: 'POST', headers: JSON_HEADERS, body: JSON.stringify(payload) }),
  upload: <T = unknown>(formData: FormData, onProgress?: (pct: number) => void) => upload<T>(formData, onProgress),

  integrations: () => request<Integrations>('/api/integrations'),
  saveIntegrations: (cfg: Integrations) =>
    request<Integrations>('/api/integrations', { method: 'POST', headers: JSON_HEADERS, body: JSON.stringify(cfg) }),
  verifyIntegration: (kind: TrackerKind) => request<OkResponse>(`/api/integrations/${kind}/verify`, { method: 'POST' }),
  // Every tracker shares one import route; the ticket ref goes in `key`
  // (Jira `PROJ-123`, GitHub `owner/repo#42`, GitLab `group/project#7`) or in
  // `id` (Confluence page id, Trello card id).
  importFrom: (kind: TrackerKind, payload: ImportRequest) =>
    request<unknown>(`/api/integrations/${kind}/import`, {
      method: 'POST',
      headers: JSON_HEADERS,
      body: JSON.stringify(payload)
    }),

  // Integrations are a catalog of n8n marketplace integrations: ctxforge
  // implements no connector, it records which node is enabled and the
  // parameters its node needs. The workflow id and the shared n8n base URL are
  // managed by ctxforge, so they are never part of the request.
  n8n: () => request<N8nView>('/api/integrations/n8n'),
  addN8n: (payload: N8nAddRequest) =>
    request<{ instances: N8nView['instances'] }>('/api/integrations/n8n', {
      method: 'POST',
      headers: JSON_HEADERS,
      body: JSON.stringify(payload)
    }),
  toggleN8n: (id: string, enabled: boolean) =>
    request<{ instances: N8nView['instances'] }>(`/api/integrations/n8n/${encodeURIComponent(id)}/toggle`, {
      method: 'POST',
      headers: JSON_HEADERS,
      body: JSON.stringify({ enabled })
    }),
  removeN8n: (id: string) =>
    request<{ instances: N8nView['instances'] }>(`/api/integrations/n8n/${encodeURIComponent(id)}`, {
      method: 'DELETE'
    }),

  // The service inventory: the third-party services the analysis found, with
  // the note and replacement the user owns. It feeds the rewrite hand-off.
  inventory: () => request<InventoryView>('/api/inventory'),
  saveInventory: (payload: InventoryUpsert) =>
    request<{ entries: InventoryEntry[] }>('/api/inventory', {
      method: 'POST',
      headers: JSON_HEADERS,
      body: JSON.stringify(payload)
    }),
  removeInventory: (id: string) =>
    request<{ entries: InventoryEntry[] }>(`/api/inventory/${encodeURIComponent(id)}`, { method: 'DELETE' }),

  models: () => request<Models>('/api/models'),
  progress: () => request<Progress>('/api/progress'),
  prompt: (tool?: string) => request<PromptView>('/api/prompt' + (tool ? `?tool=${encodeURIComponent(tool)}` : '')),
  savePrompt: (p: PromptSubmit) =>
    request<unknown>('/api/prompt', { method: 'POST', headers: JSON_HEADERS, body: JSON.stringify(p) }),
  promptHistory: () => request<EventsResponse>('/api/prompt/history'),
  deletePromptHistory: (id: string) =>
    request<OkResponse>(`/api/prompt/history/${encodeURIComponent(id)}`, { method: 'DELETE' }),
  analyze: (payload: AnalyzeRequest) =>
    request<unknown>('/api/analyze', { method: 'POST', headers: JSON_HEADERS, body: JSON.stringify(payload) }),

  // Process ledger: the audit log and the deferred queue share one table.
  // Filters live in the URL so a filtered view is linkable and survives reload.
  events: (filters: EventFilters = {}) => {
    const q = new URLSearchParams()
    if (filters.kind) q.set('kind', filters.kind)
    if (filters.status) q.set('status', filters.status)
    if (filters.limit) q.set('limit', String(filters.limit))
    const qs = q.toString()
    return request<EventsResponse>('/api/events' + (qs ? `?${qs}` : ''))
  },
  enqueueEvent: (e: EventInput) =>
    request<Event>('/api/events', { method: 'POST', headers: JSON_HEADERS, body: JSON.stringify(e) }),
  sendEvent: (id: string) => request<OkResponse>(`/api/events/${encodeURIComponent(id)}/send`, { method: 'POST' }),
  deleteEvent: (id: string) => request<OkResponse>(`/api/events/${encodeURIComponent(id)}`, { method: 'DELETE' }),
  clearEvents: () => request<OkResponse>('/api/events', { method: 'DELETE' }),

  // Clarifications. The analysis raises the questions (written under
  // .ai-context/questions/); the user only reads and answers them. The UI never
  // authors a question and never invents an answer.
  questions: () => request<QuestionsResponse>('/api/questions'),
  question: (id: string) => request<Question>(`/api/questions/${encodeURIComponent(id)}`),
  answerQuestion: (id: string, payload: { answer: string; respondent?: string }) =>
    request<OkResponse>(`/api/questions/${encodeURIComponent(id)}/answer`, {
      method: 'POST',
      headers: JSON_HEADERS,
      body: JSON.stringify(payload)
    }),

  // Re-write to: a Kanban of curated optimized targets plus user tickets.
  // ctxforge only offers upgrades over the detected stack, so a downgrade can
  // never be placed. The user moves a ticket Evaluate -> Todo; the scheduler
  // drives it to Done; a Done ticket can be reopened with a reason.
  rewrite: () => request<RewriteView>('/api/rewrite'),
  addRewriteCard: (payload: { target: string; note?: string }) =>
    request<RewriteMutation>('/api/rewrite/cards', {
      method: 'POST',
      headers: JSON_HEADERS,
      body: JSON.stringify(payload)
    }),
  addRewriteTicket: (payload: RewriteTicketInput) =>
    request<RewriteTicketResult>('/api/rewrite/tickets', {
      method: 'POST',
      headers: JSON_HEADERS,
      body: JSON.stringify(payload)
    }),
  moveRewriteCard: (id: string, column: string) =>
    request<RewriteMutation>(`/api/rewrite/cards/${encodeURIComponent(id)}/move`, {
      method: 'POST',
      headers: JSON_HEADERS,
      body: JSON.stringify({ column })
    }),
  reopenRewriteCard: (id: string, payload: RewriteReopenInput) =>
    request<RewriteMutation>(`/api/rewrite/cards/${encodeURIComponent(id)}/reopen`, {
      method: 'POST',
      headers: JSON_HEADERS,
      body: JSON.stringify(payload)
    }),
  removeRewriteCard: (id: string) =>
    request<RewriteMutation>(`/api/rewrite/cards/${encodeURIComponent(id)}`, { method: 'DELETE' }),

  // The skills editor browses the detected tool's real skills directory (e.g.
  // .claude/skills) so the user sees every skill the project has, not just the
  // ctxforge-analyze bundle. Nothing is stored inside ctxforge.
  skills: (tool?: string) => request<SkillsView>('/api/skills' + toolQuery(tool)),
  skill: (path: string, tool?: string) => request<SkillFile>(`/api/skills/${encodeSkillPath(path)}${toolQuery(tool)}`),
  saveSkill: (path: string, content: string, tool?: string) =>
    request<OkResponse>(`/api/skills/${encodeSkillPath(path)}${toolQuery(tool)}`, {
      method: 'PUT',
      headers: JSON_HEADERS,
      body: JSON.stringify({ content })
    }),
  deleteSkill: (path: string, tool?: string) =>
    request<OkResponse>(`/api/skills/${encodeSkillPath(path)}${toolQuery(tool)}`, { method: 'DELETE' })
}

export type Api = typeof api

function toolQuery(tool?: string): string {
  return tool ? `?tool=${encodeURIComponent(tool)}` : ''
}

function encodeSkillPath(path: string): string {
  return String(path)
    .split('/')
    .map((seg) => encodeURIComponent(seg))
    .join('/')
}

// upload uses XHR so the UI can show real byte progress.
function upload<T = unknown>(formData: FormData, onProgress?: (pct: number) => void): Promise<T> {
  return new Promise((resolve, reject) => {
    const xhr = new XMLHttpRequest()
    xhr.open('POST', '/api/knowledge/upload')
    xhr.withCredentials = true
    xhr.upload.onprogress = (e: ProgressEvent) => {
      if (onProgress && e.lengthComputable) onProgress(Math.round((e.loaded / e.total) * 100))
    }
    xhr.onload = () => {
      let body: unknown
      try {
        body = JSON.parse(xhr.responseText)
      } catch {
        body = xhr.responseText
      }
      if (xhr.status >= 200 && xhr.status < 300) {
        // Upload is a write: drop memoized reads so the next list load is fresh.
        clearRequestCache()
        resolve(body as T)
        return
      }
      let message = `Upload failed (${xhr.status})`
      if (body && typeof body === 'object' && 'error' in body) {
        message = String(body.error)
      }
      reject(new ApiError(message, xhr.status))
    }
    xhr.onerror = () => reject(new Error('Network error during upload'))
    xhr.send(formData)
  })
}
