/**
 * Tiny safe markdown subset: ATX headings (#..######), **bold**, unordered (-, *, +)
 * and ordered (1.) lists, paragraphs, line breaks inside paragraphs. Everything else is
 * rendered as plain text. Produces an AST rendered by Vue (text nodes, auto-escaped),
 * plus an escaped HTML serializer for non-Vue use. Raw HTML is never interpreted.
 */

export interface Inline {
  text: string
  bold: boolean
}

export type Block =
  | { type: 'heading'; level: number; inlines: Inline[] }
  | { type: 'paragraph'; lines: Inline[][] }
  | { type: 'list'; ordered: boolean; items: Inline[][] }

export function parseInline(src: string): Inline[] {
  const out: Inline[] = []
  const re = /\*\*(.+?)\*\*|__(.+?)__/g
  let last = 0
  let m: RegExpExecArray | null
  while ((m = re.exec(src))) {
    if (m.index > last) out.push({ text: src.slice(last, m.index), bold: false })
    out.push({ text: m[1] ?? m[2], bold: true })
    last = m.index + m[0].length
  }
  if (last < src.length) out.push({ text: src.slice(last), bold: false })
  return out.filter((i) => i.text.length > 0)
}

const HEADING = /^(#{1,6})\s+(.*?)\s*#*\s*$/
const UL = /^\s*[-*+]\s+(.*)$/
const OL = /^\s*\d+[.)]\s+(.*)$/

export function parseMarkdown(md: string): Block[] {
  const blocks: Block[] = []
  const lines = (md ?? '').replace(/\r\n?/g, '\n').split('\n')
  let para: Inline[][] | null = null
  let list: { ordered: boolean; items: Inline[][] } | null = null

  const flush = () => {
    if (para) blocks.push({ type: 'paragraph', lines: para })
    if (list) blocks.push({ type: 'list', ordered: list.ordered, items: list.items })
    para = null
    list = null
  }

  for (const raw of lines) {
    const line = raw.trimEnd()
    if (!line.trim()) {
      flush()
      continue
    }
    let m = HEADING.exec(line)
    if (m) {
      flush()
      blocks.push({ type: 'heading', level: m[1].length, inlines: parseInline(m[2]) })
      continue
    }
    const ul = UL.exec(line)
    const ol = ul ? null : OL.exec(line)
    if (ul || ol) {
      const ordered = !!ol
      if (para) flush()
      if (list && list.ordered !== ordered) flush()
      if (!list) list = { ordered, items: [] }
      list.items.push(parseInline((ul ?? ol)![1]))
      continue
    }
    if (list) {
      // continuation line of the last list item
      const items: Inline[][] = list.items
      items[items.length - 1].push({ text: ' ', bold: false }, ...parseInline(line.trim()))
      continue
    }
    if (!para) para = []
    para.push(parseInline(line.trim()))
  }
  flush()
  return blocks
}

export function escapeHtml(s: string): string {
  return s
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
    .replace(/'/g, '&#39;')
}

function inlinesToHtml(inl: Inline[]): string {
  return inl.map((i) => (i.bold ? `<strong>${escapeHtml(i.text)}</strong>` : escapeHtml(i.text))).join('')
}

/** Escaped HTML serialization of the AST. */
export function renderMarkdownHtml(md: string): string {
  return parseMarkdown(md)
    .map((b) => {
      switch (b.type) {
        case 'heading':
          return `<h${b.level}>${inlinesToHtml(b.inlines)}</h${b.level}>`
        case 'paragraph':
          return `<p>${b.lines.map(inlinesToHtml).join('<br>')}</p>`
        case 'list': {
          const tag = b.ordered ? 'ol' : 'ul'
          return `<${tag}>${b.items.map((i) => `<li>${inlinesToHtml(i)}</li>`).join('')}</${tag}>`
        }
      }
    })
    .join('\n')
}
