import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import type { Integrations, IntegrationView } from './types'

// Mock fetch globally; api.ts calls fetch for everything except upload (XHR).
const fetchMock = vi.fn()
vi.stubGlobal('fetch', fetchMock)

// Import after stubbing global fetch.
const { api, clearRequestCache } = await import('./api')

function jsonResponse(body: unknown, status = 200) {
  return {
    ok: status >= 200 && status < 300,
    status,
    text: async () => (typeof body === 'string' ? body : JSON.stringify(body))
  }
}

const emptyIntegration: IntegrationView = {
  baseUrl: '',
  email: '',
  token: '',
  hasToken: false,
  scopeId: '',
  scopeRoles: ''
}

beforeEach(() => {
  fetchMock.mockReset()
  // Reads are memoized per view; drop the memo so each test fetches afresh.
  clearRequestCache()
})

afterEach(() => {
  vi.restoreAllMocks()
})

describe('api.session', () => {
  it('GETs /api/session without a view signal (reads are never aborted)', async () => {
    fetchMock.mockResolvedValue(jsonResponse({ local: true, authenticated: true }))
    const res = await api.session()
    const [path, opts] = fetchMock.mock.calls[0]
    expect(path).toBe('/api/session')
    expect(opts.credentials).toBe('same-origin')
    // A read is detached from the view's abort signal, so an in-flight read
    // always settles and can never leave a page stuck on "Loading…".
    expect(opts.signal).toBeUndefined()
    expect(res.local).toBe(true)
  })
})

describe('api.unlock', () => {
  it('POSTs pin to /api/session', async () => {
    fetchMock.mockResolvedValue(jsonResponse({ ok: true }))
    await api.unlock('1234')
    const [path, opts] = fetchMock.mock.calls[0]
    expect(path).toBe('/api/session')
    expect(opts.method).toBe('POST')
    expect(JSON.parse(opts.body).pin).toBe('1234')
  })

  it('carries the view abort signal on a write', async () => {
    fetchMock.mockResolvedValue(jsonResponse({ ok: true }))
    await api.unlock('1234')
    // A write is not idempotent, so it stays tied to the view signal.
    expect(fetchMock.mock.calls[0][1].signal).toBeInstanceOf(AbortSignal)
  })
})

describe('api.logout', () => {
  it('POSTs to /api/session/logout', async () => {
    fetchMock.mockResolvedValue(jsonResponse({ ok: true }))
    await api.logout()
    expect(fetchMock.mock.calls[0][1].method).toBe('POST')
  })
})

describe('api.facts', () => {
  it('GETs /api/facts', async () => {
    fetchMock.mockResolvedValue(jsonResponse({ languages: [] }))
    const res = await api.facts()
    expect(fetchMock.mock.calls[0][0]).toBe('/api/facts')
    expect(res.languages).toEqual([])
  })
})

describe('api.setupStatus / initialize', () => {
  it('GETs /api/setup', async () => {
    fetchMock.mockResolvedValue(jsonResponse({ initialized: false }))
    const res = await api.setupStatus()
    expect(fetchMock.mock.calls[0][0]).toBe('/api/setup')
    expect(res.initialized).toBe(false)
  })

  it('POSTs to /api/setup with no agent', async () => {
    fetchMock.mockResolvedValue(jsonResponse({ initialized: true, agent: 'claude' }))
    const res = await api.initialize()
    const [path, opts] = fetchMock.mock.calls[0]
    expect(path).toBe('/api/setup')
    expect(opts.method).toBe('POST')
    expect(JSON.parse(opts.body).agent).toBe('')
    expect(res.initialized).toBe(true)
  })

  it('POSTs a chosen agent', async () => {
    fetchMock.mockResolvedValue(jsonResponse({ initialized: true, agent: 'cursor' }))
    await api.initialize('cursor')
    expect(JSON.parse(fetchMock.mock.calls[0][1].body).agent).toBe('cursor')
  })
})

describe('api.settings / saveSettings', () => {
  it('GETs /api/settings', async () => {
    fetchMock.mockResolvedValue(jsonResponse({ llmUrl: 'x' }))
    await api.settings()
    expect(fetchMock.mock.calls[0][0]).toBe('/api/settings')
  })

  it('POSTs settings', async () => {
    fetchMock.mockResolvedValue(jsonResponse({ ok: true }))
    await api.saveSettings({ chatModel: 'llama3.1' })
    const [path, opts] = fetchMock.mock.calls[0]
    expect(path).toBe('/api/settings')
    expect(opts.method).toBe('POST')
    expect(JSON.parse(opts.body).chatModel).toBe('llama3.1')
  })
})

describe('api.documents / addText / query / deleteDocument', () => {
  it('lists documents', async () => {
    fetchMock.mockResolvedValue(jsonResponse([]))
    await api.documents()
    expect(fetchMock.mock.calls[0][0]).toBe('/api/knowledge/documents')
  })

  it('adds text', async () => {
    fetchMock.mockResolvedValue(jsonResponse({ id: 'x' }))
    await api.addText({ id: 'x', content: 'hello', scope: { id: '', roles: [] } })
    const [path, opts] = fetchMock.mock.calls[0]
    expect(path).toBe('/api/knowledge/text')
    expect(opts.method).toBe('POST')
  })

  it('queries', async () => {
    fetchMock.mockResolvedValue(jsonResponse([]))
    await api.query({ text: 'q' })
    const [path, opts] = fetchMock.mock.calls[0]
    expect(path).toBe('/api/knowledge/query')
    expect(opts.method).toBe('POST')
  })

  it('deletes a document', async () => {
    fetchMock.mockResolvedValue(jsonResponse({ ok: true }))
    await api.deleteDocument('doc-1')
    expect(fetchMock.mock.calls[0][0]).toBe('/api/knowledge/documents/doc-1')
    expect(fetchMock.mock.calls[0][1].method).toBe('DELETE')
  })

  it('encodes document id in delete URL', async () => {
    fetchMock.mockResolvedValue(jsonResponse({ ok: true }))
    await api.deleteDocument('a/b c')
    expect(fetchMock.mock.calls[0][0]).toBe('/api/knowledge/documents/a%2Fb%20c')
  })
})

describe('api.integrations', () => {
  const all: Integrations = {
    jira: emptyIntegration,
    confluence: emptyIntegration,
    github: emptyIntegration,
    gitlab: emptyIntegration,
    trello: emptyIntegration
  }

  it('lists', async () => {
    fetchMock.mockResolvedValue(jsonResponse({ jira: {}, confluence: {} }))
    await api.integrations()
    expect(fetchMock.mock.calls[0][0]).toBe('/api/integrations')
  })

  it('saves', async () => {
    fetchMock.mockResolvedValue(jsonResponse({ ok: true }))
    await api.saveIntegrations(all)
    expect(fetchMock.mock.calls[0][1].method).toBe('POST')
  })

  it('verifies a tracker', async () => {
    fetchMock.mockResolvedValue(jsonResponse({ ok: true }))
    await api.verifyIntegration('github')
    expect(fetchMock.mock.calls[0][0]).toBe('/api/integrations/github/verify')
  })

  it('imports a jira issue by key', async () => {
    fetchMock.mockResolvedValue(jsonResponse({ id: 'jira-1' }))
    await api.importFrom('jira', { key: 'PROJ-1' })
    expect(fetchMock.mock.calls[0][0]).toBe('/api/integrations/jira/import')
  })

  it('imports a trello card by id', async () => {
    fetchMock.mockResolvedValue(jsonResponse({ id: 'card-1' }))
    await api.importFrom('trello', { id: 'card-1' })
    expect(fetchMock.mock.calls[0][0]).toBe('/api/integrations/trello/import')
  })
})

describe('api.n8n', () => {
  it('lists the catalog and instances', async () => {
    fetchMock.mockResolvedValue(
      jsonResponse({ catalog: [{ id: 'slack', name: 'Slack', category: 'Communication', docs: '' }], instances: [] })
    )
    const view = await api.n8n()
    expect(fetchMock.mock.calls[0][0]).toBe('/api/integrations/n8n')
    expect(view.catalog[0].id).toBe('slack')
  })

  it('adds an integration with enabled + params (the workflow id and URL are managed)', async () => {
    fetchMock.mockResolvedValue(jsonResponse({ instances: [] }))
    await api.addN8n({ node: 'slack', enabled: true, params: { channel: '#ops' } })
    const [path, opts] = fetchMock.mock.calls[0]
    expect(path).toBe('/api/integrations/n8n')
    expect(opts.method).toBe('POST')
    const body = JSON.parse(opts.body)
    expect(body.node).toBe('slack')
    expect(body.enabled).toBe(true)
    expect(body.params.channel).toBe('#ops')
    expect(body.workflowId).toBeUndefined()
    expect(body.baseUrl).toBeUndefined()
  })

  it('toggles an integration', async () => {
    fetchMock.mockResolvedValue(jsonResponse({ instances: [] }))
    await api.toggleN8n('slack', false)
    const [path, opts] = fetchMock.mock.calls[0]
    expect(path).toBe('/api/integrations/n8n/slack/toggle')
    expect(opts.method).toBe('POST')
    expect(JSON.parse(opts.body).enabled).toBe(false)
  })

  it('removes an integration by id', async () => {
    fetchMock.mockResolvedValue(jsonResponse({ instances: [] }))
    await api.removeN8n('slack')
    const [path, opts] = fetchMock.mock.calls[0]
    expect(path).toBe('/api/integrations/n8n/slack')
    expect(opts.method).toBe('DELETE')
  })
})

describe('api.models / progress / analyze', () => {
  it('lists models', async () => {
    fetchMock.mockResolvedValue(jsonResponse({ embedding: [], chat: [], vision: [] }))
    await api.models()
    expect(fetchMock.mock.calls[0][0]).toBe('/api/models')
  })

  it('gets progress', async () => {
    fetchMock.mockResolvedValue(jsonResponse({ total: 22 }))
    await api.progress()
    expect(fetchMock.mock.calls[0][0]).toBe('/api/progress')
  })

  it('analyzes', async () => {
    fetchMock.mockResolvedValue(jsonResponse({}))
    await api.analyze({ engine: 'llm', model: 'llama3.1' })
    expect(fetchMock.mock.calls[0][0]).toBe('/api/analyze')
    expect(fetchMock.mock.calls[0][1].method).toBe('POST')
  })
})

describe('api.prompt', () => {
  it('gets default prompt', async () => {
    fetchMock.mockResolvedValue(jsonResponse({ template: 'x' }))
    await api.prompt()
    expect(fetchMock.mock.calls[0][0]).toBe('/api/prompt')
  })

  it('gets prompt for specific tool', async () => {
    fetchMock.mockResolvedValue(jsonResponse({ tool: 'copilot' }))
    await api.prompt('copilot')
    expect(fetchMock.mock.calls[0][0]).toBe('/api/prompt?tool=copilot')
  })

  it('saves prompt', async () => {
    fetchMock.mockResolvedValue(jsonResponse({ eventId: 'e1' }))
    await api.savePrompt({ tool: 'claude', resolved: 'x' })
    expect(fetchMock.mock.calls[0][1].method).toBe('POST')
  })

  it('lists history', async () => {
    fetchMock.mockResolvedValue(jsonResponse({ history: [] }))
    await api.promptHistory()
    expect(fetchMock.mock.calls[0][0]).toBe('/api/prompt/history')
  })

  it('deletes history entry', async () => {
    fetchMock.mockResolvedValue(jsonResponse({ ok: true }))
    await api.deletePromptHistory('evt-1')
    expect(fetchMock.mock.calls[0][0]).toBe('/api/prompt/history/evt-1')
    expect(fetchMock.mock.calls[0][1].method).toBe('DELETE')
  })
})

describe('api.events', () => {
  it('lists events without filters', async () => {
    fetchMock.mockResolvedValue(jsonResponse({ events: [], total: 0 }))
    await api.events()
    expect(fetchMock.mock.calls[0][0]).toBe('/api/events')
  })

  it('lists events with kind filter', async () => {
    fetchMock.mockResolvedValue(jsonResponse({ events: [], total: 0 }))
    await api.events({ kind: 'prompt.submit' })
    expect(fetchMock.mock.calls[0][0]).toBe('/api/events?kind=prompt.submit')
  })

  it('lists events with status filter', async () => {
    fetchMock.mockResolvedValue(jsonResponse({ events: [], total: 0 }))
    await api.events({ status: 'queued' })
    expect(fetchMock.mock.calls[0][0]).toBe('/api/events?status=queued')
  })

  it('lists events with limit', async () => {
    fetchMock.mockResolvedValue(jsonResponse({ events: [], total: 0 }))
    await api.events({ limit: 10 })
    expect(fetchMock.mock.calls[0][0]).toBe('/api/events?limit=10')
  })

  it('lists events with all filters', async () => {
    fetchMock.mockResolvedValue(jsonResponse({ events: [], total: 0 }))
    await api.events({ kind: 'test', status: 'done', limit: 5 })
    const url = fetchMock.mock.calls[0][0]
    expect(url).toContain('kind=test')
    expect(url).toContain('status=done')
    expect(url).toContain('limit=5')
  })

  it('enqueues an event', async () => {
    fetchMock.mockResolvedValue(jsonResponse({ id: 'e1', status: 'queued' }))
    await api.enqueueEvent({ kind: 'test', action: 'go' })
    expect(fetchMock.mock.calls[0][1].method).toBe('POST')
  })

  it('sends an event', async () => {
    fetchMock.mockResolvedValue(jsonResponse({ status: 'done' }))
    await api.sendEvent('e1')
    expect(fetchMock.mock.calls[0][0]).toBe('/api/events/e1/send')
    expect(fetchMock.mock.calls[0][1].method).toBe('POST')
  })

  it('deletes an event', async () => {
    fetchMock.mockResolvedValue(jsonResponse({ ok: true }))
    await api.deleteEvent('e1')
    expect(fetchMock.mock.calls[0][0]).toBe('/api/events/e1')
    expect(fetchMock.mock.calls[0][1].method).toBe('DELETE')
  })

  it('clears all events', async () => {
    fetchMock.mockResolvedValue(jsonResponse({ ok: true }))
    await api.clearEvents()
    expect(fetchMock.mock.calls[0][1].method).toBe('DELETE')
  })
})

describe('api.questions', () => {
  it('lists questions', async () => {
    fetchMock.mockResolvedValue(jsonResponse({ questions: [] }))
    await api.questions()
    expect(fetchMock.mock.calls[0][0]).toBe('/api/questions')
  })

  it('gets a single question', async () => {
    fetchMock.mockResolvedValue(jsonResponse({ id: 'q1' }))
    await api.question('q1')
    expect(fetchMock.mock.calls[0][0]).toBe('/api/questions/q1')
  })

  it('answers a question', async () => {
    fetchMock.mockResolvedValue(jsonResponse({ status: 'answered' }))
    await api.answerQuestion('q1', { answer: 'yes' })
    const [path, opts] = fetchMock.mock.calls[0]
    expect(path).toBe('/api/questions/q1/answer')
    expect(opts.method).toBe('POST')
    expect(JSON.parse(opts.body).answer).toBe('yes')
  })
})

describe('api.rewrite', () => {
  it('lists rewrite', async () => {
    fetchMock.mockResolvedValue(jsonResponse({ board: {} }))
    await api.rewrite()
    expect(fetchMock.mock.calls[0][0]).toBe('/api/rewrite')
  })

  it('adds a card', async () => {
    fetchMock.mockResolvedValue(jsonResponse({ board: {} }))
    await api.addRewriteCard({ target: 'rust' })
    expect(fetchMock.mock.calls[0][0]).toBe('/api/rewrite/cards')
  })

  it('creates a ticket', async () => {
    fetchMock.mockResolvedValue(jsonResponse({ board: {}, id: 'ticket-x' }))
    await api.addRewriteTicket({ title: 'Add dark mode', area: 'frontend' })
    expect(fetchMock.mock.calls[0][0]).toBe('/api/rewrite/tickets')
    expect(JSON.parse(fetchMock.mock.calls[0][1].body).title).toBe('Add dark mode')
  })

  it('moves a card', async () => {
    fetchMock.mockResolvedValue(jsonResponse({ board: {} }))
    await api.moveRewriteCard('rust', 'todo')
    expect(fetchMock.mock.calls[0][0]).toBe('/api/rewrite/cards/rust/move')
    expect(JSON.parse(fetchMock.mock.calls[0][1].body).column).toBe('todo')
  })

  it('reopens a card with a reason', async () => {
    fetchMock.mockResolvedValue(jsonResponse({ board: {} }))
    await api.reopenRewriteCard('rust', { comment: 'regression on save' })
    expect(fetchMock.mock.calls[0][0]).toBe('/api/rewrite/cards/rust/reopen')
    expect(JSON.parse(fetchMock.mock.calls[0][1].body).comment).toBe('regression on save')
  })

  it('removes a card', async () => {
    fetchMock.mockResolvedValue(jsonResponse({ board: {} }))
    await api.removeRewriteCard('rust')
    expect(fetchMock.mock.calls[0][0]).toBe('/api/rewrite/cards/rust')
    expect(fetchMock.mock.calls[0][1].method).toBe('DELETE')
  })
})

describe('api.skills', () => {
  it('lists skills', async () => {
    fetchMock.mockResolvedValue(jsonResponse({ tree: [] }))
    await api.skills()
    expect(fetchMock.mock.calls[0][0]).toBe('/api/skills')
  })

  it('lists skills for a tool', async () => {
    fetchMock.mockResolvedValue(jsonResponse({ tree: [] }))
    await api.skills('cursor')
    expect(fetchMock.mock.calls[0][0]).toBe('/api/skills?tool=cursor')
  })

  it('gets a skill', async () => {
    fetchMock.mockResolvedValue(jsonResponse({ content: 'x' }))
    await api.skill('my-skill/SKILL.md')
    expect(fetchMock.mock.calls[0][0]).toBe('/api/skills/my-skill/SKILL.md')
  })

  it('encodes skill path segments', async () => {
    fetchMock.mockResolvedValue(jsonResponse({ content: 'x' }))
    await api.skill('my skill/SKILL.md')
    expect(fetchMock.mock.calls[0][0]).toBe('/api/skills/my%20skill/SKILL.md')
  })

  it('saves a skill', async () => {
    fetchMock.mockResolvedValue(jsonResponse({ bytes: 10 }))
    await api.saveSkill('dir/SKILL.md', 'content')
    const [path, opts] = fetchMock.mock.calls[0]
    expect(path).toBe('/api/skills/dir/SKILL.md')
    expect(opts.method).toBe('PUT')
    expect(JSON.parse(opts.body).content).toBe('content')
  })

  it('deletes a skill', async () => {
    fetchMock.mockResolvedValue(jsonResponse({ ok: true }))
    await api.deleteSkill('dir/SKILL.md')
    expect(fetchMock.mock.calls[0][0]).toBe('/api/skills/dir/SKILL.md')
    expect(fetchMock.mock.calls[0][1].method).toBe('DELETE')
  })
})

describe('error handling', () => {
  it('throws with error message from body', async () => {
    fetchMock.mockResolvedValue({
      ok: false,
      status: 400,
      text: async () => JSON.stringify({ error: 'Bad request' })
    })
    await expect(api.facts()).rejects.toThrow('Bad request')
  })

  it('throws with status when no error field', async () => {
    fetchMock.mockResolvedValue({
      ok: false,
      status: 500,
      text: async () => 'Internal error'
    })
    await expect(api.facts()).rejects.toThrow('Request failed (500)')
  })

  it('sets status on error object', async () => {
    fetchMock.mockResolvedValue({
      ok: false,
      status: 403,
      text: async () => JSON.stringify({ error: 'forbidden' })
    })
    try {
      await api.facts()
      expect.fail('should have thrown')
    } catch (err) {
      expect((err as { status: number }).status).toBe(403)
    }
  })

  it('returns raw text when response is not JSON', async () => {
    fetchMock.mockResolvedValue({
      ok: true,
      status: 200,
      text: async () => 'plain text'
    })
    const res = await api.facts()
    expect(res).toBe('plain text')
  })

  it('returns null when response body is empty', async () => {
    fetchMock.mockResolvedValue({
      ok: true,
      status: 200,
      text: async () => ''
    })
    const res = await api.facts()
    expect(res).toBeNull()
  })
})

describe('api.upload (XHR)', () => {
  // The mock must be a constructor function since api.ts calls `new XMLHttpRequest()`.
  interface MockXHR {
    open: ReturnType<typeof vi.fn>
    withCredentials: boolean
    upload: { onprogress: ((e: { lengthComputable: boolean; loaded: number; total: number }) => void) | null }
    onload: (() => void) | null
    onerror: (() => void) | null
    status: number
    responseText: string
    send: ReturnType<typeof vi.fn>
  }

  function stubXHR(instance: MockXHR): void {
    function MockXHRConstructor() {
      return instance
    }
    vi.stubGlobal('XMLHttpRequest', MockXHRConstructor)
  }

  afterEach(() => {
    vi.unstubAllGlobals()
  })

  it('POSTs to /api/knowledge/upload and resolves with parsed JSON', async () => {
    const instance: MockXHR = {
      open: vi.fn(),
      withCredentials: false,
      upload: { onprogress: null },
      onload: null,
      onerror: null,
      status: 200,
      responseText: JSON.stringify({ document: { id: 'doc-1' } }),
      send: vi.fn(() => {
        setTimeout(() => {
          if (instance.onload) instance.onload()
        }, 0)
      })
    }
    stubXHR(instance)

    const formData = new FormData()
    formData.append('file', new Blob(['test']), 'test.txt')
    const result = await api.upload<{ document: { id: string } }>(formData)
    expect(instance.open).toHaveBeenCalledWith('POST', '/api/knowledge/upload')
    expect(instance.withCredentials).toBe(true)
    expect(instance.send).toHaveBeenCalledWith(formData)
    expect(result.document.id).toBe('doc-1')
  })

  it('calls onProgress during upload', async () => {
    const instance: MockXHR = {
      open: vi.fn(),
      withCredentials: false,
      upload: { onprogress: null },
      onload: null,
      onerror: null,
      status: 200,
      responseText: '{}',
      send: vi.fn(() => {
        if (instance.upload.onprogress) {
          instance.upload.onprogress({ lengthComputable: true, loaded: 50, total: 100 })
        }
        setTimeout(() => {
          if (instance.onload) instance.onload()
        }, 0)
      })
    }
    stubXHR(instance)

    const progressCalls: number[] = []
    await api.upload(new FormData(), (pct) => progressCalls.push(pct))
    expect(progressCalls).toContain(50)
  })

  it('rejects on error status', async () => {
    const instance: MockXHR = {
      open: vi.fn(),
      withCredentials: false,
      upload: { onprogress: null },
      onload: null,
      onerror: null,
      status: 413,
      responseText: JSON.stringify({ error: 'File too large' }),
      send: vi.fn(() => {
        setTimeout(() => {
          if (instance.onload) instance.onload()
        }, 0)
      })
    }
    stubXHR(instance)

    await expect(api.upload(new FormData())).rejects.toThrow('File too large')
  })

  it('rejects with generic message when no error field', async () => {
    const instance: MockXHR = {
      open: vi.fn(),
      withCredentials: false,
      upload: { onprogress: null },
      onload: null,
      onerror: null,
      status: 500,
      responseText: 'server error',
      send: vi.fn(() => {
        setTimeout(() => {
          if (instance.onload) instance.onload()
        }, 0)
      })
    }
    stubXHR(instance)

    await expect(api.upload(new FormData())).rejects.toThrow('Upload failed (500)')
  })

  it('rejects on network error', async () => {
    const instance: MockXHR = {
      open: vi.fn(),
      withCredentials: false,
      upload: { onprogress: null },
      onload: null,
      onerror: null,
      status: 0,
      responseText: '',
      send: vi.fn(() => {
        setTimeout(() => {
          if (instance.onerror) instance.onerror()
        }, 0)
      })
    }
    stubXHR(instance)

    await expect(api.upload(new FormData())).rejects.toThrow('Network error during upload')
  })

  it('returns raw text when response is not JSON', async () => {
    const instance: MockXHR = {
      open: vi.fn(),
      withCredentials: false,
      upload: { onprogress: null },
      onload: null,
      onerror: null,
      status: 200,
      responseText: 'plain text response',
      send: vi.fn(() => {
        setTimeout(() => {
          if (instance.onload) instance.onload()
        }, 0)
      })
    }
    stubXHR(instance)

    const result = await api.upload(new FormData())
    expect(result).toBe('plain text response')
  })
})

describe('api.inventory', () => {
  // The upload block calls vi.unstubAllGlobals(), which drops the module-level
  // fetch stub; re-stub it here so these tests keep hitting the mock.
  beforeEach(() => {
    vi.stubGlobal('fetch', fetchMock)
  })

  it('GETs /api/inventory', async () => {
    fetchMock.mockResolvedValue(jsonResponse({ entries: [], directory: '/p/.ai-context/inventory' }))
    const res = await api.inventory()
    expect(fetchMock.mock.calls[0][0]).toBe('/api/inventory')
    expect(res.directory).toBe('/p/.ai-context/inventory')
  })

  it('POSTs a service decision to /api/inventory', async () => {
    fetchMock.mockResolvedValue(jsonResponse({ entries: [{ id: 'mailgun', service: 'Mailgun' }] }))
    await api.saveInventory({ service: 'Mailgun', replacement: 'AWS SES' })
    const [path, opts] = fetchMock.mock.calls[0]
    expect(path).toBe('/api/inventory')
    expect(opts.method).toBe('POST')
    expect(JSON.parse(opts.body).replacement).toBe('AWS SES')
  })

  it('DELETEs /api/inventory/{id}', async () => {
    fetchMock.mockResolvedValue(jsonResponse({ entries: [] }))
    await api.removeInventory('mailgun')
    expect(fetchMock.mock.calls[0][0]).toBe('/api/inventory/mailgun')
    expect(fetchMock.mock.calls[0][1].method).toBe('DELETE')
  })
})
