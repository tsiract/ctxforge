// Shared chat primitives for the Prompt studio and the Analyze console. Both
// faces read as a chat: a thread of messages with one composer at the bottom,
// so a generated prompt and a streaming analysis output look the same to the
// eye. These are plain types — no framework code — so the routes own the state.
export type ChatRole = 'user' | 'assistant' | 'system' | 'activity'

export interface ChatMessage {
  id: string
  role: ChatRole
  // The message body. Rendered as Markdown when `markdown` is set, otherwise
  // as preformatted text (a prompt is copied verbatim, so it stays monospace).
  text: string
  meta?: string
  pending?: boolean
  markdown?: boolean
}

let seq = 0

// nextId returns a stable, collision-free id for a freshly appended message.
export function nextId(prefix = 'm'): string {
  seq += 1
  return `${prefix}-${Date.now().toString(36)}-${seq}`
}
