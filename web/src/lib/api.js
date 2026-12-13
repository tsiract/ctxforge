// Thin JSON client for the ctxforge dev server. Every request is same-origin;
// the server issues a short-lived session cookie after the PIN check.

const JSON_HEADERS = { 'Content-Type': 'application/json' }

async function request(path, options = {}) {
  const res = await fetch(path, { credentials: 'same-origin', ...options })
  const text = await res.text()
  let body = null
  if (text) {
    try {
      body = JSON.parse(text)
    } catch {
      body = text
    }
  }
  if (!res.ok) {
    const message = body && body.error ? body.error : `Request failed (${res.status})`
    const err = new Error(message)
    err.status = res.status
    throw err
  }
  return body
}

export const api = {
  session: () => request('/api/session'),
  unlock: (pin) => request('/api/session', { method: 'POST', headers: JSON_HEADERS, body: JSON.stringify({ pin }) }),
  logout: () => request('/api/session/logout', { method: 'POST' }),

  facts: () => request('/api/facts'),
  settings: () => request('/api/settings'),
  saveSettings: (s) => request('/api/settings', { method: 'POST', headers: JSON_HEADERS, body: JSON.stringify(s) }),

  documents: () => request('/api/knowledge/documents'),
  deleteDocument: (id) => request(`/api/knowledge/documents/${encodeURIComponent(id)}`, { method: 'DELETE' }),
  addText: (payload) => request('/api/knowledge/text', { method: 'POST', headers: JSON_HEADERS, body: JSON.stringify(payload) }),
  query: (payload) => request('/api/knowledge/query', { method: 'POST', headers: JSON_HEADERS, body: JSON.stringify(payload) }),
  upload: (formData, onProgress) => upload(formData, onProgress),

  integrations: () => request('/api/integrations'),
  saveIntegrations: (cfg) => request('/api/integrations', { method: 'POST', headers: JSON_HEADERS, body: JSON.stringify(cfg) }),
  importJira: (payload) => request('/api/integrations/jira/import', { method: 'POST', headers: JSON_HEADERS, body: JSON.stringify(payload) }),
  importConfluence: (payload) => request('/api/integrations/confluence/import', { method: 'POST', headers: JSON_HEADERS, body: JSON.stringify(payload) }),

  models: () => request('/api/models'),
  progress: () => request('/api/progress'),
  prompt: (tool) => request('/api/prompt' + (tool ? `?tool=${encodeURIComponent(tool)}` : '')),
  savePrompt: (p) => request('/api/prompt', { method: 'POST', headers: JSON_HEADERS, body: JSON.stringify(p) }),
  promptHistory: () => request('/api/prompt/history'),
  deletePromptHistory: (id) => request(`/api/prompt/history/${encodeURIComponent(id)}`, { method: 'DELETE' }),
  analyze: (payload) => request('/api/analyze', { method: 'POST', headers: JSON_HEADERS, body: JSON.stringify(payload) }),

  // Process ledger: the audit log and the deferred queue share one table.
  // Filters live in the URL so a filtered view is linkable and survives reload.
  events: (filters = {}) => {
    const q = new URLSearchParams()
    if (filters.kind) q.set('kind', filters.kind)
    if (filters.status) q.set('status', filters.status)
    if (filters.limit) q.set('limit', filters.limit)
    const qs = q.toString()
    return request('/api/events' + (qs ? `?${qs}` : ''))
  },
  enqueueEvent: (e) => request('/api/events', { method: 'POST', headers: JSON_HEADERS, body: JSON.stringify(e) }),
  sendEvent: (id) => request(`/api/events/${encodeURIComponent(id)}/send`, { method: 'POST' }),
  deleteEvent: (id) => request(`/api/events/${encodeURIComponent(id)}`, { method: 'DELETE' }),
  clearEvents: () => request('/api/events', { method: 'DELETE' }),

  // Clarifications. The analysis raises the questions (written under
  // .ai-context/questions/); the user only reads and answers them. The UI never
  // authors a question and never invents an answer.
  questions: () => request('/api/questions'),
  question: (id) => request(`/api/questions/${encodeURIComponent(id)}`),
  answerQuestion: (id, payload) =>
    request(`/api/questions/${encodeURIComponent(id)}/answer`, { method: 'POST', headers: JSON_HEADERS, body: JSON.stringify(payload) }),

  // Re-write to: a Kanban of curated optimized targets. ctxforge only offers
  // upgrades over the detected stack, so a downgrade can never be placed.
  // Handing a card off to an AI queues the work and scaffolds a fresh project
  // folder; the source project is never edited.
  rewrite: () => request('/api/rewrite'),
  addRewriteCard: (payload) => request('/api/rewrite/cards', { method: 'POST', headers: JSON_HEADERS, body: JSON.stringify(payload) }),
  moveRewriteCard: (target, column) =>
    request(`/api/rewrite/cards/${encodeURIComponent(target)}/move`, { method: 'POST', headers: JSON_HEADERS, body: JSON.stringify({ column }) }),
  handoffRewriteCard: (target, agent) =>
    request(`/api/rewrite/cards/${encodeURIComponent(target)}/handoff`, { method: 'POST', headers: JSON_HEADERS, body: JSON.stringify({ agent }) }),
  setRewriteCardState: (target, state) =>
    request(`/api/rewrite/cards/${encodeURIComponent(target)}/state`, { method: 'POST', headers: JSON_HEADERS, body: JSON.stringify({ state }) }),
  removeRewriteCard: (target) => request(`/api/rewrite/cards/${encodeURIComponent(target)}`, { method: 'DELETE' }),

  // The skills editor browses the detected tool's real skills directory (e.g.
  // .claude/skills) so the user sees every skill the project has, not just the
  // ctxforge-analyze bundle. Nothing is stored inside ctxforge.
  skills: (tool) => request('/api/skills' + toolQuery(tool)),
  skill: (path, tool) => request(`/api/skills/${encodeSkillPath(path)}${toolQuery(tool)}`),
  saveSkill: (path, content, tool) =>
    request(`/api/skills/${encodeSkillPath(path)}${toolQuery(tool)}`, { method: 'PUT', headers: JSON_HEADERS, body: JSON.stringify({ content }) }),
  deleteSkill: (path, tool) => request(`/api/skills/${encodeSkillPath(path)}${toolQuery(tool)}`, { method: 'DELETE' })
}

function toolQuery(tool) {
  return tool ? `?tool=${encodeURIComponent(tool)}` : ''
}

function encodeSkillPath(path) {
  return String(path)
    .split('/')
    .map((seg) => encodeURIComponent(seg))
    .join('/')
}

// upload uses XHR so the UI can show real byte progress.
function upload(formData, onProgress) {
  return new Promise((resolve, reject) => {
    const xhr = new XMLHttpRequest()
    xhr.open('POST', '/api/knowledge/upload')
    xhr.withCredentials = true
    xhr.upload.onprogress = (e) => {
      if (onProgress && e.lengthComputable) onProgress(Math.round((e.loaded / e.total) * 100))
    }
    xhr.onload = () => {
      let body = null
      try {
        body = JSON.parse(xhr.responseText)
      } catch {
        body = xhr.responseText
      }
      if (xhr.status >= 200 && xhr.status < 300) resolve(body)
      else reject(new Error((body && body.error) || `Upload failed (${xhr.status})`))
    }
    xhr.onerror = () => reject(new Error('Network error during upload'))
    xhr.send(formData)
  })
}
