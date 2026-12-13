import { describe, it, expect, beforeEach, vi } from 'vitest'
import { render, cleanup, fireEvent, waitFor } from '@testing-library/svelte'
import Lock from './Lock.svelte'

// The api mock can be overridden per-test via vi.mocked().
vi.mock('../lib/api', () => ({
  api: {
    unlock: vi.fn()
  }
}))

import { api } from '../lib/api'

beforeEach(() => {
  cleanup()
  vi.clearAllMocks()
  // Default: successful unlock.
  vi.mocked(api.unlock).mockResolvedValue({ ok: true })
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
    const input = container.querySelector('input') as HTMLInputElement
    expect(input).toBeTruthy()
    expect(input.getAttribute('placeholder')).toBe('••••••')
  })

  it('unlock button is disabled when pin is empty', () => {
    const { getByRole } = render(Lock)
    const btn = getByRole('button', { name: 'Unlock' }) as HTMLButtonElement
    expect(btn.disabled).toBe(true)
  })

  it('unlock button is enabled when pin is entered', async () => {
    const { getByRole, container } = render(Lock)
    const input = container.querySelector('input') as HTMLInputElement
    await fireEvent.input(input, { target: { value: '1234' } })
    const btn = getByRole('button', { name: 'Unlock' }) as HTMLButtonElement
    expect(btn.disabled).toBe(false)
  })

  it('shows error message when unlock fails', async () => {
    vi.mocked(api.unlock).mockRejectedValue(new Error('Wrong PIN'))
    const { getByRole, container, getByText } = render(Lock)
    const input = container.querySelector('input') as HTMLInputElement
    await fireEvent.input(input, { target: { value: 'wrong' } })
    const btn = getByRole('button', { name: 'Unlock' }) as HTMLButtonElement
    await fireEvent.click(btn)
    await waitFor(() => {
      expect(getByText('Wrong PIN')).toBeTruthy()
    })
  })

  it('clears error on retry', async () => {
    vi.mocked(api.unlock).mockRejectedValueOnce(new Error('Wrong PIN')).mockResolvedValueOnce({ ok: true })
    const { getByRole, container, queryByText } = render(Lock)
    const input = container.querySelector('input') as HTMLInputElement
    await fireEvent.input(input, { target: { value: 'wrong' } })
    const btn = getByRole('button', { name: 'Unlock' }) as HTMLButtonElement
    await fireEvent.click(btn)
    await waitFor(() => expect(queryByText('Wrong PIN')).toBeTruthy())
    // Retry with correct pin.
    await fireEvent.click(btn)
    await waitFor(() => expect(queryByText('Wrong PIN')).toBeNull())
  })

  it('does not submit when pin is empty', async () => {
    const { getByRole } = render(Lock)
    const form = (getByRole('button', { name: 'Unlock' }) as HTMLButtonElement).closest('form')
    expect(form).toBeTruthy()
    // Submitting the form with empty pin should not call api.unlock.
    await fireEvent.submit(form!)
    expect(api.unlock).not.toHaveBeenCalled()
  })
})
