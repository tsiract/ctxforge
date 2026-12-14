import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { render, cleanup, waitFor } from '@testing-library/svelte'
import { router } from '../lib/router.svelte'
import Integrations from './Integrations.svelte'

// The Integrations page loads its catalog once on mount. A spurious popstate
// (mobile browsers fire one without a location change) used to abort that read,
// and an aborted read resolved to a promise that never settles — leaving the
// page stuck on "Loading…" forever. This guards that regression: the page must
// recover and render its catalog.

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
  fetchMock.mockReset()
  // Resolve shortly after the call, but reject with an AbortError if the
  // request's signal aborts first — exactly what the browser does.
  fetchMock.mockImplementation((_path: string, opts: RequestInit = {}) => {
    return new Promise((resolve, reject) => {
      const signal = opts.signal
      const timer = setTimeout(() => resolve(jsonResponse(n8nBody)), 10)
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
  it('keeps loading when a spurious popstate arrives mid-request', async () => {
    const { getByText, queryByText } = render(Integrations)
    await waitFor(() => expect(fetchMock).toHaveBeenCalled())
    // A history event with no location change must not tear the live view down.
    window.dispatchEvent(new PopStateEvent('popstate'))
    await waitFor(() => expect(getByText('Slack')).toBeTruthy(), { timeout: 2000 })
    expect(queryByText('Loading…')).toBeNull()
  })
})
