import { copyFileSync, mkdirSync, readFileSync } from 'node:fs'
import { basename, join, resolve } from 'node:path'
import { defineConfig } from '@maizzle/framework'

const target = resolve('../internal/emailtmpl/templates')
const templates = ['code_and_link', 'code_only', 'link_only', 'notice', 'security_notice']
const sentinels: Record<string, string> = {
  '#fe0001': '{{ .BrandColor }}',
  '#fe0002': '{{ .BrandTextColor }}',
}
const maxBytes = 60 * 1024

function check(name: string, html: string) {
  const fail = (why: string) => {
    throw new Error(`${name}: ${why}`)
  }
  if (/fe000[12]/i.test(html)) fail('a color sentinel survived')
  if (!html.includes('{{ .BrandColor }}')) fail('the brand color is unused')
  if (!html.includes('<!--[if mso]>')) fail('the MSO conditionals are gone')
  const actions = html.match(/\{\{[\s\S]*?\}\}/g) ?? []
  const stripped = html.replace(/\{\{[\s\S]*?\}\}/g, '')
  if (stripped.includes('{{') || stripped.includes('}}')) fail('an action delimiter is unbalanced')
  let depth = 0
  for (const a of actions) {
    if (!/^\{\{ (html \.[A-Z][A-Za-z]+|\.Brand(Text)?Color|(if|range) \.[A-Z][A-Za-z]+|else|end) \}\}$/.test(a)) fail(`unexpected action ${a}`)
    if (a.startsWith('{{ if ') || a.startsWith('{{ range ')) depth++
    if (a === '{{ end }}' && --depth < 0) fail('an end has no matching if or range')
  }
  if (depth !== 0) fail('an if or a range is never closed')
  if (/<(table|tbody|tr)\b[^>]*>\s*\{\{|<\/(td|tr|tbody)>\s*\{\{|\}\}\s*<(td|tr|tbody)\b/.test(html)) fail('an action sits directly inside table markup')
  if (!html.includes('>{{ html .Body }}<')) fail('the body copy gained whitespace that pre-line would render')
  if (Buffer.byteLength(html) > maxBytes) fail(`${Buffer.byteLength(html)} bytes is too close to the Gmail clipping limit`)
}

export default defineConfig({
  content: ['templates/*.vue'],
  output: { path: 'build/templates', extension: 'gotmpl' },
  static: { source: [] },
  html: { format: true },
  afterTransform({ html }) {
    return Object.entries(sentinels).reduce((out, [hex, action]) => out.replaceAll(hex, action), html)
  },
  afterBuild({ files }) {
    const built = new Map(files.map((file) => [basename(file, '.gotmpl'), file]))
    for (const template of templates) {
      if (!built.has(template)) throw new Error(`${template} was not built`)
    }
    if (built.size !== templates.length) throw new Error(`expected ${templates.length} templates, built ${built.size}`)
    for (const [name, file] of built) check(name, readFileSync(file, 'utf8'))
    mkdirSync(target, { recursive: true })
    for (const [name, file] of built) copyFileSync(file, join(target, `${name}.gotmpl`))
  },
})
