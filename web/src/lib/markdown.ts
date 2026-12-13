// Tiny dependency-free Markdown renderer used by the skill editor preview.
// It escapes HTML first, then applies a safe subset: headings, emphasis,
// inline code, fenced code, links, lists, blockquotes, rules and tables.

function esc(s: unknown): string {
  return String(s).replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;')
}

function inline(s: string): string {
  return s
    .replace(/`([^`]+)`/g, '<code>$1</code>')
    .replace(/\*\*([^*]+)\*\*/g, '<strong>$1</strong>')
    .replace(/(^|[^*])\*([^*]+)\*/g, '$1<em>$2</em>')
    .replace(/\[([^\]]+)\]\(([^)\s]+)\)/g, '<a href="$2" target="_blank" rel="noopener noreferrer">$1</a>')
}

function splitRow(line: string): string[] {
  let l = line.trim()
  if (l.startsWith('|')) l = l.slice(1)
  if (l.endsWith('|')) l = l.slice(0, -1)
  return l.split('|').map((c) => c.trim())
}

export function renderMarkdown(src: string | null | undefined): string {
  const text = (src ?? '').replace(/\r\n?/g, '\n')
  const codes: string[] = []
  const stripped = text.replace(/```[^\n]*\n([\s\S]*?)```/g, (_: string, body: string) => {
    const idx = codes.push(`<pre><code>${esc(body.replace(/\n+$/, ''))}</code></pre>`) - 1
    return `\u0000C${idx}\u0000`
  })
  const lines = stripped.split('\n')

  let html = ''
  let para: string[] = []
  let list: 'ul' | 'ol' | null = null

  const flushPara = (): void => {
    if (para.length) {
      html += `<p>${inline(esc(para.join(' ')))}</p>`
      para = []
    }
  }
  const closeList = (): void => {
    if (list) {
      html += `</${list}>`
      list = null
    }
  }
  const openList = (type: 'ul' | 'ol'): void => {
    if (list !== type) {
      closeList()
      html += `<${type}>`
      list = type
    }
  }

  for (let i = 0; i < lines.length; i++) {
    const line = lines[i]
    // The NUL character is a deliberate sentinel: code fences are replaced by
    // \u0000C<index>\u0000 placeholders so they survive inline processing and
    // cannot collide with real prose.
    // eslint-disable-next-line no-control-regex
    const code = line.match(/^\u0000C(\d+)\u0000$/)
    if (code) {
      flushPara()
      closeList()
      html += codes[Number(code[1])]
      continue
    }
    if (!line.trim()) {
      flushPara()
      closeList()
      continue
    }
    const heading = line.match(/^(#{1,6})\s+(.*)$/)
    if (heading) {
      flushPara()
      closeList()
      const level = Math.min(heading[1].length, 6)
      html += `<h${level}>${inline(esc(heading[2].trim()))}</h${level}>`
      continue
    }
    if (/^\s*(-{3,}|\*{3,}|_{3,})\s*$/.test(line)) {
      flushPara()
      closeList()
      html += '<hr>'
      continue
    }
    if (/^\s*>/.test(line)) {
      flushPara()
      closeList()
      html += `<blockquote>${inline(esc(line.replace(/^\s*>\s?/, '')))}</blockquote>`
      continue
    }
    const next = lines[i + 1] ?? ''
    if (line.includes('|') && /^\s*\|?[\s:|-]+\|[\s:|-]*$/.test(next)) {
      const header = splitRow(line)
      const rows: string[][] = []
      i += 2
      while (i < lines.length && lines[i].includes('|') && lines[i].trim()) {
        rows.push(splitRow(lines[i]))
        i++
      }
      i--
      flushPara()
      closeList()
      html += '<table><thead><tr>' + header.map((c) => `<th>${inline(esc(c))}</th>`).join('') + '</tr></thead><tbody>'
      for (const r of rows) html += '<tr>' + r.map((c) => `<td>${inline(esc(c))}</td>`).join('') + '</tr>'
      html += '</tbody></table>'
      continue
    }
    const ul = line.match(/^\s*[-*+]\s+(.*)$/)
    const ol = line.match(/^\s*\d+[.)]\s+(.*)$/)
    if (ul) {
      flushPara()
      openList('ul')
      html += `<li>${inline(esc(ul[1]))}</li>`
      continue
    }
    if (ol) {
      flushPara()
      openList('ol')
      html += `<li>${inline(esc(ol[1]))}</li>`
      continue
    }
    closeList()
    para.push(line.trim())
  }
  flushPara()
  closeList()
  return html
}
