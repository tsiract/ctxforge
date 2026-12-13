import { describe, it, expect } from 'vitest'
import { renderMarkdown } from './markdown.js'

describe('renderMarkdown', () => {
  it('returns empty string for null input', () => {
    expect(renderMarkdown(null)).toBe('')
  })

  it('returns empty string for undefined input', () => {
    expect(renderMarkdown(undefined)).toBe('')
  })

  it('renders a paragraph', () => {
    expect(renderMarkdown('Hello world')).toBe('<p>Hello world</p>')
  })

  it('renders headings h1-h6', () => {
    expect(renderMarkdown('# Title')).toBe('<h1>Title</h1>')
    expect(renderMarkdown('## Sub')).toBe('<h2>Sub</h2>')
    expect(renderMarkdown('### H3')).toBe('<h3>H3</h3>')
    expect(renderMarkdown('#### H4')).toBe('<h4>H4</h4>')
    expect(renderMarkdown('##### H5')).toBe('<h5>H5</h5>')
    expect(renderMarkdown('###### H6')).toBe('<h6>H6</h6>')
  })

  it('renders bold text', () => {
    expect(renderMarkdown('**bold**')).toBe('<p><strong>bold</strong></p>')
  })

  it('renders italic text', () => {
    expect(renderMarkdown('*italic*')).toBe('<p><em>italic</em></p>')
  })

  it('renders inline code', () => {
    expect(renderMarkdown('`code`')).toBe('<p><code>code</code></p>')
  })

  it('renders links', () => {
    const out = renderMarkdown('[text](https://example.com)')
    expect(out).toContain('<a href="https://example.com"')
    expect(out).toContain('target="_blank"')
    expect(out).toContain('rel="noopener noreferrer"')
    expect(out).toContain('>text</a>')
  })

  it('renders unordered lists', () => {
    const out = renderMarkdown('- a\n- b\n- c')
    expect(out).toContain('<ul>')
    expect(out).toContain('<li>a</li>')
    expect(out).toContain('<li>b</li>')
    expect(out).toContain('<li>c</li>')
    expect(out).toContain('</ul>')
  })

  it('renders ordered lists', () => {
    const out = renderMarkdown('1. first\n2. second')
    expect(out).toContain('<ol>')
    expect(out).toContain('<li>first</li>')
    expect(out).toContain('<li>second</li>')
    expect(out).toContain('</ol>')
  })

  it('renders blockquote', () => {
    const out = renderMarkdown('> quoted text')
    expect(out).toContain('<blockquote>')
    expect(out).toContain('quoted text')
    expect(out).toContain('</blockquote>')
  })

  it('renders horizontal rule', () => {
    const out = renderMarkdown('---')
    expect(out).toContain('<hr>')
  })

  it('renders fenced code block', () => {
    const out = renderMarkdown('```js\nconsole.log(1)\n```')
    expect(out).toContain('<pre><code>')
    expect(out).toContain('console.log(1)')
    expect(out).toContain('</code></pre>')
  })

  it('renders table', () => {
    const out = renderMarkdown('| A | B |\n|---|---|\n| 1 | 2 |')
    expect(out).toContain('<table>')
    expect(out).toContain('<thead>')
    expect(out).toContain('<th>A</th>')
    expect(out).toContain('<th>B</th>')
    expect(out).toContain('<tbody>')
    expect(out).toContain('<td>1</td>')
    expect(out).toContain('<td>2</td>')
    expect(out).toContain('</table>')
  })

  it('escapes HTML in text', () => {
    const out = renderMarkdown('<script>alert(1)</script>')
    expect(out).not.toContain('<script>')
    expect(out).toContain('&lt;script&gt;')
  })

  it('escapes HTML inside code blocks', () => {
    const out = renderMarkdown('```\n<div>hello</div>\n```')
    expect(out).not.toContain('<div>hello</div>')
    expect(out).toContain('&lt;div&gt;')
  })

  it('handles mixed content: heading, list, paragraph', () => {
    const out = renderMarkdown('# Title\n\n- item\n\nParagraph text')
    expect(out).toContain('<h1>Title</h1>')
    expect(out).toContain('<ul>')
    expect(out).toContain('<li>item</li>')
    expect(out).toContain('<p>Paragraph text</p>')
  })

  it('handles empty lines between paragraphs', () => {
    const out = renderMarkdown('First\n\nSecond')
    expect(out).toContain('<p>First</p>')
    expect(out).toContain('<p>Second</p>')
  })

  it('renders star bullet list', () => {
    const out = renderMarkdown('* item')
    expect(out).toContain('<ul>')
    expect(out).toContain('<li>item</li>')
  })

  it('renders plus bullet list', () => {
    const out = renderMarkdown('+ item')
    expect(out).toContain('<ul>')
    expect(out).toContain('<li>item</li>')
  })

  it('renders numbered list with paren', () => {
    const out = renderMarkdown('1) item')
    expect(out).toContain('<ol>')
    expect(out).toContain('<li>item</li>')
  })

  it('normalizes CRLF line endings', () => {
    const out = renderMarkdown('line1\r\nline2')
    expect(out).toContain('<p>line1 line2</p>')
  })

  it('normalizes CR line endings', () => {
    const out = renderMarkdown('line1\rline2')
    expect(out).toContain('<p>line1 line2</p>')
  })
})
