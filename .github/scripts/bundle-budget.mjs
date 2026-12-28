// Fails when the first visit downloads more JS and CSS than docs/design.md
// allows. Counts what the home page needs: the entry, the larger language and
// the page itself. `make budget` runs it on a build made with a manifest.
import { existsSync, readFileSync } from 'node:fs'
import { gzipSync } from 'node:zlib'

const budget = 90_000
const dir = process.argv[2]
const manifest = JSON.parse(readFileSync(`${dir}/.vite/manifest.json`, 'utf8'))
const size = (file) => gzipSync(readFileSync(`${dir}/${file}`), { level: 9 }).length

function files(key, seen = new Set(), out = new Set()) {
  if (seen.has(key)) return out
  seen.add(key)
  const chunk = manifest[key]
  if (!chunk) throw new Error(`${key} is not in the bundle; update this script`)
  for (const file of [chunk.file, ...(chunk.css ?? [])]) out.add(file)
  for (const next of chunk.imports ?? []) files(next, seen, out)
  return out
}

const total = (set) => [...set].reduce((sum, file) => sum + size(file), 0)
const language = ['en', 'id']
  .map((l) => files(`src/lib/i18n/${l}.ts`))
  .reduce((a, b) => (total(a) > total(b) ? a : b))
const first = new Set([...files('index.html'), ...language, ...files('src/pages/Home.svelte')])
if (existsSync(`${dir}/theme.js`)) first.add('theme.js')

for (const file of first) console.log(`${String(size(file)).padStart(7)}  ${file}`)
console.log(`${String(total(first)).padStart(7)}  of ${budget} bytes, gzip`)
if (total(first) > budget) {
  console.error('The first load is over the budget. Load something on demand, or make the case in the pull request.')
  process.exit(1)
}
