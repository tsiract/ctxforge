import { describe, it, expect, beforeEach } from 'vitest'
import { render, cleanup } from '@testing-library/svelte'
import ChatMessage from './ChatMessage.svelte'
import type { ChatMessage as Msg } from './types'

beforeEach(cleanup)

// A minimal message; each test overrides just what it exercises.
function msg(over: Partial<Msg>): Msg {
  return { id: 'm1', role: 'assistant', text: '', ...over }
}

describe('ChatMessage', () => {
  it('renders a user turn as a right-aligned bubble', () => {
    const { container, getByText } = render(ChatMessage, { message: msg({ role: 'user', text: 'hello there' }) })
    expect(getByText('hello there')).toBeTruthy()
    expect(container.querySelector('.chat-row-user')).toBeTruthy()
  })

  it('renders a system turn as a quiet note', () => {
    const { container } = render(ChatMessage, { message: msg({ role: 'system', text: 'Adapted for Claude' }) })
    expect(container.querySelector('.chat-system')?.textContent).toContain('Adapted for Claude')
  })

  it('renders an activity line', () => {
    const { container, getByText } = render(ChatMessage, { message: msg({ role: 'activity', text: 'reading facts' }) })
    expect(getByText('reading facts')).toBeTruthy()
    expect(container.querySelector('.chat-activity')).toBeTruthy()
  })

  it('renders an assistant prompt as preformatted text', () => {
    const { container } = render(ChatMessage, { message: msg({ role: 'assistant', text: 'PROMPT', markdown: false }) })
    expect(container.querySelector('.chat-pre')?.textContent).toBe('PROMPT')
  })

  it('renders markdown for an assistant reply', () => {
    const { container } = render(ChatMessage, {
      message: msg({ role: 'assistant', text: '**bold**', markdown: true })
    })
    expect(container.querySelector('strong')?.textContent).toBe('bold')
  })

  it('shows a typing indicator while pending and no actions', () => {
    const { container } = render(ChatMessage, { message: msg({ role: 'assistant', text: '', pending: true }) })
    expect(container.querySelector('.chat-typing')).toBeTruthy()
    expect(container.querySelector('.chat-actions')).toBeNull()
  })
})
