// Allows only our own scripts, by a Content-Security-Policy inside the page, so that it holds on any host.
// Cloudflare, for one, adds its analytics script to pages; the promise is that nothing is loaded from other hosts.
import { createHash } from 'node:crypto'
import { readFileSync, writeFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'

const dist = fileURLToPath(new URL('../dist/', import.meta.url))
for (const file of ['index.html', 'id/index.html', 'compare/index.html', 'id/compare/index.html', '404.html']) {
  const html = readFileSync(dist + file, 'utf8')
  const inline = [...html.matchAll(/<script(?![^>]*\bsrc=)(?![^>]*application\/ld\+json)[^>]*>([\s\S]*?)<\/script>/g)]
  const hashes = new Set(inline.map(([, code]) => `'sha256-${createHash('sha256').update(code).digest('base64')}'`))
  const policy = `script-src 'self' ${[...hashes].join(' ')}; object-src 'none'; base-uri 'none'`
  const at = html.search(/<head[^>]*>/)
  if (at < 0) throw new Error(`${file} has no <head>`)
  const end = html.indexOf('>', at) + 1
  // The encoding has to stand within the first kilobyte, so it stays in front.
  const charset = /^\s*<meta charset=[^>]*>/i.exec(html.slice(end))?.[0].length ?? 0
  writeFileSync(dist + file, `${html.slice(0, end + charset)}<meta http-equiv="Content-Security-Policy" content="${policy}">${html.slice(end + charset)}`)
}
console.log('csp: scripts from other hosts are refused')
