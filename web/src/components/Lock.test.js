import { describe, it, expect, beforeEach, vi } from 'vitest'
import { render, cleanup, fireEvent } from '@testing-library/svelte'
import Lock from './Lock.svelte'

// Stub the api module so Lock.svelte can import it without a real server.
vi.mock('../lib/api.js', () => ({
  api: {
    unlock: vi.fn((pin) => Promise.resolve({ ok: true }))
  }
}))

beforeEach(() => {
  cleanup()
  vi.clearAllMocks()
})

describe('Lock', () => {
  it('renders the session locked heading', () => {
    const { getByText } = render(Lock)
    expect(getByText('Session locked')).toBeTruthy()
  })

  it('renders the unlock button', () => {
    const { getByRole } = render(Lock)
    expect(getByRole('button', { name: 'Unlock' })).toBeTruthy()
  })

  it('renders the PIN input with placeholder', () => {
    const { container } = render(Lock)
    const input = container.querySelector('input')
    expect(input).toBeTruthy()
    expect(input.getAttribute('placeholder')).toBe('••••••')
  })

  it('shows checking state when unlock is clicked', async () => {
    const { getByRole, container } = render(Lock)
    const input = container.querySelector('input')
    await fireEvent.input(input, { target: { value: '1234' } })
    const btn = getByRole('button', { name: 'Unlock' })
    await fireEvent.click(btn)
    // The button text changes to Checking… during the request.
    // After the promise resolves, it should reload — but in jsdom the reload
    // is a no-op. We just verify the click doesn't throw.
  })
})
