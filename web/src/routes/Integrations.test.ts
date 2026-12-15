import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { render, cleanup, waitFor } from '@testing-library/svelte'
import { router } from '../lib/router.svelte'
import { app } from '../lib/app.svelte'
import { clearRequestCache } from '../lib/api'
import Integrations from './Integrations.svelte'

// The Integrations page loads its catalog once on mount. A view change (or a
// spurious popstate, which mobile browsers fire without a location change) used
// to abort that read, and an aborted read resolved to a promise that never
// settles — leaving the page stuck on "Loading…" forever. Reads are no longer
// tied to the view signal, so the load always settles. These tests guard that
// regression: the page must always render its catalog.

const n8nBody = {
  catalog: [{ id: 'slack', name: 'Slack', category: 'Communication', docs: 'https://x', params: [] }],
  instances: [],
  directory: '/tmp/x',
  n8nUrl: 'http://localhost:5678'
}

function jsonResponse(body: unknown, status = 200) {
  return {
    ok: status >= 200 && status < 300,
    status,
    text: async () => JSON.stringify(body)
  }
}

const fetchMock = vi.fn()
vi.stubGlobal('fetch', fetchMock)

beforeEach(() => {
  window.history.replaceState({}, '', '/integrations')
  router.sync()
  cleanup()
  clearRequestCache()
  fetchMock.mockReset()
  // Resolve shortly after the call, but reject with an AbortError if the
  // request's signal aborts first — exactly what the browser does.
  fetchMock.mockImplementation((_path: string, opts: RequestInit = {}) => {
    return new Promise((resolve, reject) => {
      const signal = opts.signal
      const timer = setTimeout(() => resolve(jsonResponse(n8nBody)), 120)
      const onAbort = () => {
        clearTimeout(timer)
        const err = new Error('The operation was aborted.')
        err.name = 'AbortError'
        reject(err)
      }
      if (signal?.aborted) onAbort()
      else signal?.addEventListener('abort', onAbort)
    })
  })
})

afterEach(() => {
  vi.restoreAllMocks()
})

describe('Integrations route', () => {
  it('renders when a spurious popstate arrives mid-request', async () => {
    const { getByText, queryByText } = render(Integrations)
    await waitFor(() => expect(fetchMock).toHaveBeenCalled())
    // A history event with no location change must not tear the live view down.
    window.dispatchEvent(new PopStateEvent('popstate'))
    await waitFor(() => expect(getByText('Slack')).toBeTruthy(), { timeout: 2000 })
    expect(queryByText('Loading…')).toBeNull()
  })

  it('renders after multiple view changes during the read', async () => {
    const { getByText, queryByText } = render(Integrations)
    await waitFor(() => expect(fetchMock).toHaveBeenCalledTimes(1))
    // A view change no longer aborts an in-flight read (a read is idempotent and
    // memoized), so it must still settle: the page renders instead of waiting
    // forever on a promise that can no longer resolve. This was the "stuck on
    // Loading…" regression.
    app.beginView()
    app.beginView()
    await waitFor(() => expect(getByText('Slack')).toBeTruthy(), { timeout: 2000 })
    expect(queryByText('Loading…')).toBeNull()
    // The read was issued once and simply allowed to finish.
    expect(fetchMock).toHaveBeenCalledTimes(1)
  })

  it('renders a node whose params are null instead of crashing on .length', async () => {
    // The server once sent `params: null` for a node with no parameters (the
    // "Code" node), which threw in paramSummary and parked the page on
    // "Loading…". The page must normalize a null list and still render.
    const body = {
      catalog: [{ id: 'code', name: 'Code', category: 'Core', docs: 'https://x', params: null }],
      instances: [],
      directory: '/tmp/x',
      n8nUrl: ''
    }
    fetchMock.mockImplementation(() => Promise.resolve(jsonResponse(body)))
    const { getByText, queryByText } = render(Integrations)
    await waitFor(() => expect(getByText('Code')).toBeTruthy(), { timeout: 2000 })
    expect(getByText('No setup needed')).toBeTruthy()
    expect(queryByText('Loading…')).toBeNull()
  })
})
