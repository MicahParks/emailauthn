import { mkdirSync, readFileSync, writeFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { parseArgs } from 'node:util'
import { crc32, deflateSync } from 'node:zlib'

const here = dirname(fileURLToPath(import.meta.url))
const built = join(here, 'build/templates')
const out = join(here, 'build/preview')
const locales = join(here, '../internal/emailtmpl/locales')

const { values: args } = parseArgs({
  options: {
    locale: { type: 'string', default: 'en' },
    purpose: { type: 'string', default: 'sign_in' },
    notice: { type: 'string', default: 'recovery_code_used' },
    code: { type: 'string', default: '493817' },
    brand: { type: 'string', default: '#4f46e5' },
    minutes: { type: 'string', default: '10' },
  },
})

const escapeHTML = (s) =>
  String(s).replace(/[&<>'"]/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', "'": '&#39;', '"': '&#34;' })[c])

function parse(source) {
  const root = []
  const stack = [{ branch: root }]
  const push = (node) => stack.at(-1).branch.push(node)
  let last = 0
  for (const match of source.matchAll(/\{\{\s*([\s\S]*?)\s*\}\}/g)) {
    push({ text: source.slice(last, match.index) })
    last = match.index + match[0].length
    const expr = match[1]
    let m
    if ((m = /^(if|range) \.(\w+)$/.exec(expr))) {
      const node = { field: m[2], each: m[1] === 'range', then: [], otherwise: [] }
      push(node)
      stack.push({ node, branch: node.then })
    } else if (expr === 'else') {
      stack.at(-1).branch = stack.at(-1).node.otherwise
    } else if (expr === 'end') {
      if (stack.length === 1) throw new Error('{{ end }} without {{ if }} or {{ range }}')
      stack.pop()
    } else if ((m = /^html \.(\w+)$/.exec(expr))) {
      push({ value: m[1], escape: true })
    } else if ((m = /^\.(\w+)$/.exec(expr))) {
      push({ value: m[1] })
    } else {
      throw new Error(`unsupported action {{ ${expr} }}`)
    }
  }
  if (stack.length !== 1) throw new Error('{{ if }} or {{ range }} without {{ end }}')
  root.push({ text: source.slice(last) })
  return root
}

function execute(nodes, data) {
  const field = (name) => {
    if (!(name in data)) throw new Error(`the template uses an unknown field .${name}`)
    return data[name]
  }
  return nodes
    .map((node) => {
      if ('text' in node) return node.text
      if (node.each) return field(node.field).map((item) => execute(node.then, item)).join('')
      if ('then' in node) {
        const value = field(node.field)
        return execute((Array.isArray(value) ? value.length : value) ? node.then : node.otherwise, data)
      }
      return node.escape ? escapeHTML(field(node.value)) : String(field(node.value))
    })
    .join('')
}

function contrastColor(hex) {
  const channel = (i) => {
    const c = parseInt(hex.slice(i, i + 2), 16) / 255
    return c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4
  }
  const luminance = 0.2126 * channel(1) + 0.7152 * channel(3) + 0.0722 * channel(5)
  return (luminance + 0.05) / 0.05 >= 1.05 / (luminance + 0.05) ? '#111827' : '#ffffff'
}

function fitLogo(width, height) {
  const scale = Math.min(200 / width, 48 / height, 1)
  return [Math.max(Math.round(width * scale), 1), Math.max(Math.round(height * scale), 1)]
}

const glyphs = {
  A: ['.###.', '#...#', '#...#', '#####', '#...#', '#...#', '#...#'],
  C: ['.####', '#....', '#....', '#....', '#....', '#....', '.####'],
  M: ['#...#', '##.##', '#.#.#', '#.#.#', '#...#', '#...#', '#...#'],
  E: ['#####', '#....', '#....', '####.', '#....', '#....', '#####'],
}

function logo(ink, accent) {
  const width = 296
  const height = 96
  const pixels = Buffer.alloc(width * height * 4)
  const rgb = (hex) => [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16))
  const fill = (x0, y0, w, h, hex, radius = 0) => {
    const color = rgb(hex)
    for (let y = y0; y < y0 + h; y++) {
      for (let x = x0; x < x0 + w; x++) {
        const dx = Math.max(x0 + radius - x, x - (x0 + w - 1 - radius), 0)
        const dy = Math.max(y0 + radius - y, y - (y0 + h - 1 - radius), 0)
        if (dx * dx + dy * dy > radius * radius) continue
        pixels.set([...color, 255], (y * width + x) * 4)
      }
    }
  }
  fill(0, 12, 72, 72, accent, 18)
  fill(22, 34, 28, 28, contrastColor(accent), 14)
  ;[...'ACME'].forEach((letter, n) => {
    glyphs[letter].forEach((row, y) => {
      ;[...row].forEach((cell, x) => {
        if (cell === '#') fill(96 + n * 52 + x * 8, 20 + y * 8, 8, 8, ink)
      })
    })
  })
  const rows = Buffer.alloc(height * (width * 4 + 1))
  for (let y = 0; y < height; y++) pixels.copy(rows, y * (width * 4 + 1) + 1, y * width * 4, (y + 1) * width * 4)
  const chunk = (type, data) => {
    const body = Buffer.concat([Buffer.from(type), data])
    const frame = Buffer.alloc(body.length + 8)
    frame.writeUInt32BE(data.length, 0)
    body.copy(frame, 4)
    frame.writeUInt32BE(crc32(body), body.length + 4)
    return frame
  }
  const header = Buffer.alloc(13)
  header.writeUInt32BE(width, 0)
  header.writeUInt32BE(height, 4)
  header.set([8, 6, 0, 0, 0], 8)
  const png = Buffer.concat([
    Buffer.from([137, 80, 78, 71, 13, 10, 26, 10]),
    chunk('IHDR', header),
    chunk('IDAT', deflateSync(rows)),
    chunk('IEND', Buffer.alloc(0)),
  ])
  return { png, width, height }
}

const oneLine = (s) => s.split(/\s+/).filter(Boolean).join(' ')

const product = 'Acme'

function view(preset, copy, { withLogo, link, code }) {
  if (preset === 'code_only') link = ''
  if (preset === 'link_only' || preset === 'notice') code = ''
  const [body, linkCaption] = preset === 'link_only' ? [copy.linkBody, copy.linkFallback] : [copy.body, copy.linkCaption]
  const fill = (s = '') => s.replaceAll('{product}', product).replaceAll('{minutes}', args.minutes).replaceAll('{code}', code)
  const [logoWidth, logoHeight] = withLogo ? fitLogo(light.width, light.height) : [0, 0]
  return {
    Lang: args.locale,
    Subject: oneLine(fill(copy.subject)),
    Preheader: oneLine(fill(copy.preheader)),
    ProductName: product,
    LogoURL: withLogo ? 'logo-light.png' : '',
    LogoDarkURL: withLogo ? 'logo-dark.png' : '',
    LogoWidth: String(logoWidth),
    LogoHeight: String(logoHeight),
    LogoLinkURL: withLogo ? 'https://acme.example' : '',
    Heading: fill(copy.heading),
    Body: fill(body),
    Code: code,
    CodeCaption: fill(copy.codeCaption),
    Link: link,
    ButtonLabel: fill(copy.buttonLabel),
    LinkCaption: fill(linkCaption),
    ExpiryNote: fill(copy.expiryNote),
    SafetyNote: fill(copy.safetyNote),
    FooterText: withLogo ? 'Acme Inc, 1 Main St, Springfield' : '',
    BrandColor: args.brand,
    BrandTextColor: contrastColor(args.brand),
  }
}

function securityView(shared, { withLogo }) {
  const kind = shared.kinds[args.notice]
  if (!kind) throw new Error(`the ${args.locale} locale has no ${args.notice} notice`)
  const fill = (s) => s.replaceAll('{product}', product).replaceAll('{email}', 'n•••@acme.example').replaceAll('{provider}', 'GitHub')
  const details = [
    [shared.passkey, args.notice.startsWith('passkey_') ? "Nadia's MacBook" : ''],
    [shared.recoveryCodesLeft, args.notice === 'recovery_code_used' ? '7' : ''],
    [shared.when, '2026-12-12 14:05 UTC'],
    [shared.device, shared.deviceOn.replace('{browser}', 'Chrome').replace('{os}', 'macOS')],
    [shared.ipAddress, '2001:db8:85a3::8a2e:370:7334'],
  ]
  return {
    ...view('notice', { subject: kind.subject, preheader: kind.body, heading: kind.heading, body: kind.body }, { withLogo, link: withLogo ? 'https://acme.example/support' : '', code: '' }),
    Subject: oneLine(fill(kind.subject)),
    Preheader: oneLine(fill(kind.body)),
    Heading: fill(kind.heading),
    Body: fill(kind.body),
    Details: details.filter(([, value]) => value).map(([Label, Value]) => ({ Label, Value })),
    Reassurance: shared.reassurance,
    Warning: fill(withLogo ? shared.warningSupport : shared.warning),
    ButtonLabel: shared.supportLabel,
  }
}

if (!/^#[0-9a-f]{6}$/.test(args.brand)) throw new Error(`--brand ${args.brand} is not #rrggbb`)

const locale = JSON.parse(readFileSync(join(locales, `${args.locale}.json`), 'utf8'))
const authCopy = locale.purposes[args.purpose]
if (!authCopy) throw new Error(`the ${args.locale} locale has no ${args.purpose} copy`)
const presets = !authCopy.buttonLabel ? ['code_only'] : !authCopy.codeCaption ? ['link_only'] : ['code_and_link', 'code_only', 'link_only']

const noticeCopy = {
  subject: 'Dana invited you to Acme',
  preheader: 'Dana Whitfield invited you to join the Acme team.',
  heading: 'Join the Acme team',
  body: 'Dana Whitfield invited you to join the Acme team on EmailAuthn.\nAccept the invitation to manage projects, API keys, and email settings.',
  codeCaption: '',
  buttonLabel: 'Accept invitation',
  linkCaption: '',
  expiryNote: '',
  safetyNote: "This invitation expires in 7 days. If you weren't expecting it, you can ignore this email.",
}

const light = logo('#18181b', args.brand)
const dark = logo('#fafafa', args.brand)

mkdirSync(out, { recursive: true })
writeFileSync(join(out, 'logo-light.png'), light.png)
writeFileSync(join(out, 'logo-dark.png'), dark.png)

const sample = {
  link: 'https://app.acme.example/auth/callback?token=ea_lt_9f2c7b1e4a6d8c3f5b7a9e1d2c4f6a8b0e1d3c5f7a9b',
  code: args.code,
}
const pages = []
for (const preset of [...presets, 'notice', 'security_notice']) {
  const template = parse(readFileSync(join(built, `${preset}.gotmpl`), 'utf8'))
  for (const withLogo of [true, false]) {
    const name = `${preset}-${withLogo ? 'logo' : 'text'}.html`
    const data =
      preset === 'security_notice'
        ? securityView(locale.securityNotice, { withLogo })
        : view(preset, preset === 'notice' ? noticeCopy : authCopy, { ...sample, withLogo })
    writeFileSync(join(out, name), execute(template, data))
    pages.push(name)
  }
}

writeFileSync(
  join(out, 'index.html'),
  `<!doctype html><meta charset="utf-8"><title>Email previews</title><ul>${pages.map((p) => `<li><a href="${p}">${p}</a></li>`).join('')}</ul>\n`,
)
console.log(`Wrote ${pages.length} previews to ${out}`)
