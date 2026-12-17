import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { escapeHtml, parseMarkdown, renderMarkdownHtml } from './markdown'
import SafeMarkdown from '../components/SafeMarkdown.vue'

describe('safe markdown renderer', () => {
  it('parses headings, bold text, lists, and paragraphs', () => {
    const md = [
      '## 今日复盘',
      '',
      '今天活跃 **3 小时**，表现不错。',
      '继续保持。',
      '',
      '- 工作：2 小时',
      '- 学习：1 小时',
      '',
      '1. 早点休息',
      '2. 明天继续',
    ].join('\n')

    const blocks = parseMarkdown(md)
    expect(blocks).toHaveLength(4)
    expect(blocks[0]).toMatchObject({ type: 'heading', level: 2 })
    expect(blocks[1]).toMatchObject({ type: 'paragraph' })
    expect(blocks[2]).toMatchObject({ type: 'list', ordered: false })
    expect(blocks[3]).toMatchObject({ type: 'list', ordered: true })

    const html = renderMarkdownHtml(md)
    expect(html).toContain('<h2>今日复盘</h2>')
    expect(html).toContain('<strong>3 小时</strong>')
    expect(html).toContain('<br>')
    expect(html).toContain('<ul><li>工作：2 小时</li><li>学习：1 小时</li></ul>')
    expect(html).toContain('<ol><li>早点休息</li><li>明天继续</li></ol>')
  })

  it('escapes raw HTML and XSS payloads in HTML output', () => {
    const xss = '<script>alert("xss")</script>\n\n**<img src=x onerror=alert(1)>** & \'quotes\''
    const html = renderMarkdownHtml(xss)
    expect(html).not.toContain('<script>')
    expect(html).not.toContain('<img')
    expect(html).toContain('&lt;script&gt;alert(&quot;xss&quot;)&lt;/script&gt;')
    expect(html).toContain('<strong>&lt;img src=x onerror=alert(1)&gt;</strong>')
    expect(html).toContain('&amp; &#39;quotes&#39;')
    expect(escapeHtml(`<a href="x">'&</a>`)).toBe('&lt;a href=&quot;x&quot;&gt;&#39;&amp;&lt;/a&gt;')
  })

  it('renders XSS payloads safely as text nodes in SafeMarkdown.vue', () => {
    const payload = '## <script>window.__pwned=1</script>\n\n- <img src=x onerror=alert(1)>'
    const wrapper = mount(SafeMarkdown, { props: { content: payload } })
    expect(wrapper.find('script').exists()).toBe(false)
    expect(wrapper.find('img').exists()).toBe(false)
    expect(wrapper.text()).toContain('<script>window.__pwned=1</script>')
    expect(wrapper.text()).toContain('<img src=x onerror=alert(1)>')
  })
})
