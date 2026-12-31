// The last step of a build: is the page still light, does every link lead
// somewhere, and does nothing load from another host? Fails when not.
import { existsSync, readFileSync, readdirSync, statSync } from 'node:fs'
import { dirname, join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { gzipSync } from 'node:zlib'

const at = (path) => fileURLToPath(new URL(path, import.meta.url))
const dist = at('../dist')
const root = at('../..')
const base = (process.env.SITE_BASE || '/').replace(/\/?$/, '/')
const site = (process.env.SITE_URL || '').replace(/\/$/, '')
const problems = []
const size = (file) => gzipSync(readFileSync(file), { level: 9 }).length
const file = (url) => join(dist, url.slice(base.length))

const REPO = 'https://github.com/0xDxTz/gapura'
const BUDGET = { page: 45_000, script: 8_000, font: 45_000 }

/** Follows the static imports of a script, so shared pieces are counted once. */
function scripts(url, seen) {
  if (seen.has(url)) return
  seen.add(url)
  const path = file(url)
  if (!existsSync(path)) return
  for (const [, to] of readFileSync(path, 'utf8').matchAll(/(?:from|import)\s*["'](\.\/[^"']+)["']/g)) scripts(base + join(dirname(url.slice(base.length)), to), seen)
}

for (const page of ['index.html', 'id/index.html', 'compare/index.html', 'id/compare/index.html', '404.html']) {
  const html = readFileSync(join(dist, page), 'utf8')
  const attributes = [...html.matchAll(/\s(?:href|src|srcset|component-url|renderer-url|before-hydration-url|data-src)="([^"]*)"/g)].map((m) => m[1])
  const js = new Set()
  let css = 0
  for (const link of new Set(attributes)) {
    const url = site && link.startsWith(`${site}/`) ? link.slice(site.length) : link
    if (url.startsWith('#')) {
      if (!html.includes(`id="${url.slice(1)}"`)) problems.push(`${page}: nothing has the id ${url}`)
    } else if (url.startsWith(`${REPO}/blob/main/`)) {
      const [path] = url.slice(`${REPO}/blob/main/`.length).split('#')
      // docs/status.md is written at the same time as this page. Remove the exception when it is there.
      if (!existsSync(join(root, path)) && !(path === 'docs/status.md' && process.env.SITE_PUBLIC !== '1')) problems.push(`${page}: the repository has no ${path}`)
    } else if (url.startsWith(base)) {
      const [path] = url.split(/[?#]/)
      const target = path.endsWith('/') ? `${path}index.html` : path
      if (!existsSync(file(target))) problems.push(`${page}: ${path} does not exist`)
      if (path.endsWith('.js')) scripts(path, js)
      if (path.endsWith('.css')) css += size(file(path))
    } else if (!/^https:\/\//.test(url)) problems.push(`${page}: "${url}" does not begin with ${base}`)
  }
  for (const [tag] of html.matchAll(/<(?:script|link|img|source|iframe)\b[^>]*>/g)) {
    if (/(?:src|srcset|href)="(?:https?:)?\/\//.test(tag) && !/rel="(?:canonical|alternate)"/.test(tag)) problems.push(`${page}: loads from another host: ${tag}`)
  }
  const sums = { page: size(join(dist, page)) + css, script: [...js].reduce((n, url) => n + size(file(url)), 0) }
  for (const [what, sum] of Object.entries(sums)) {
    console.log(`${page.padEnd(21)} ${what.padEnd(7)} ${String(sum).padStart(6)} of ${BUDGET[what]} bytes, gzip`)
    if (sum > BUDGET[what]) problems.push(`${page}: ${what} is over the budget`)
  }
}

const fonts = readdirSync(join(dist, '_astro')).filter((f) => f.endsWith('.woff2')).reduce((n, f) => n + statSync(resolve(dist, '_astro', f)).size, 0)
console.log(`${'fonts'.padEnd(29)} ${String(fonts).padStart(6)} of ${BUDGET.font} bytes`)
if (fonts > BUDGET.font) problems.push('the fonts are over the budget')

for (const p of problems) console.error(`- ${p}`)
if (problems.length) process.exit(1)
