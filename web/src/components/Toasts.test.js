import { describe, it, expect, beforeEach } from 'vitest'
import { render, cleanup } from '@testing-library/svelte'
import Toasts from './Toasts.svelte'
import { app } from '../lib/app.svelte.js'

beforeEach(() => {
  app.toasts = []
  cleanup()
})

describe('Toasts', () => {
  it('renders nothing when there are no toasts', () => {
    const { container } = render(Toasts)
    // The component renders a fixed container; with no toasts it should have
    // no toast buttons.
    expect(container.querySelectorAll('button').length).toBe(0)
  })

  it('renders a toast message when one is added', () => {
    app.toast('Test message')
    const { getByText } = render(Toasts)
    expect(getByText('Test message')).toBeTruthy()
  })

  it('renders multiple toasts', () => {
    app.toast('First')
    app.toast('Second')
    const { getByText } = render(Toasts)
    expect(getByText('First')).toBeTruthy()
    expect(getByText('Second')).toBeTruthy()
  })

  it('toast can be dismissed by clicking', async () => {
    app.toast('Clickable')
    const { getByText, container } = render(Toasts)
    const btn = container.querySelector('button')
    expect(btn).toBeTruthy()
    // The toast renders as a button; clicking dismisses it.
    btn.click()
    expect(app.toasts.find((t) => t.message === 'Clickable')).toBeUndefined()
  })
})
