// Allows only our own scripts, by adding a Content-Security-Policy to dist/_headers.
// Cloudflare may add its analytics script to a page; the promise is that nothing is loaded from other hosts.
import { createHash } from 'node:crypto'
import { appendFileSync, readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'

const dist = fileURLToPath(new URL('../dist/', import.meta.url))
let rules = ''
for (const [path, file] of [['/', 'index.html'], ['/id/', 'id/index.html']]) {
  const html = readFileSync(dist + file, 'utf8')
  const inline = [...html.matchAll(/<script(?![^>]*\bsrc=)(?![^>]*application\/ld\+json)[^>]*>([\s\S]*?)<\/script>/g)]
  const hashes = new Set(inline.map(([, code]) => `'sha256-${createHash('sha256').update(code).digest('base64')}'`))
  rules += `${path}\n  Content-Security-Policy: script-src 'self' ${[...hashes].join(' ')}; object-src 'none'; base-uri 'none'\n`
}
appendFileSync(`${dist}_headers`, rules)
console.log("headers: scripts from other hosts are refused")
