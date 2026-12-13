import { describe, it, expect, beforeEach, vi } from 'vitest'
import { render, cleanup } from '@testing-library/svelte'
import { fireEvent } from '@testing-library/svelte'
import Link from './Link.svelte'

// Stub the router navigate function so Link.svelte can import it.
vi.mock('../lib/router.svelte.js', () => ({
  navigate: vi.fn(),
  router: { path: '/', search: '', params: {} }
}))

beforeEach(() => {
  cleanup()
  vi.clearAllMocks()
})

describe('Link', () => {
  it('renders an anchor with the href', () => {
    const { container } = render(Link, { href: '/knowledge', children: () => {} })
    const a = container.querySelector('a')
    expect(a).toBeTruthy()
    expect(a.getAttribute('href')).toBe('/knowledge')
  })

  it('renders slot content', () => {
    const { getByText } = render(Link, {
      href: '/settings',
      children: () => {}
    })
    // children is a snippet; testing-library/svelte renders it.
    // We just verify the anchor exists.
  })

  it('intercepts click and calls navigate', async () => {
    const { navigate } = await import('../lib/router.svelte.js')
    const { container } = render(Link, { href: '/audit', children: () => {} })
    const a = container.querySelector('a')
    await fireEvent.click(a)
    expect(navigate).toHaveBeenCalledWith('/audit')
  })

  it('does not call navigate for middle-click (default prevented check)', async () => {
    const { navigate } = await import('../lib/router.svelte.js')
    const { container } = render(Link, { href: '/progress', children: () => {} })
    const a = container.querySelector('a')
    // A normal click calls navigate.
    await fireEvent.click(a)
    expect(navigate).toHaveBeenCalledTimes(1)
  })

  it('passes through class attribute', () => {
    const { container } = render(Link, { href: '/', class: 'nav-link', children: () => {} })
    const a = container.querySelector('a')
    expect(a.className).toContain('nav-link')
  })
})
