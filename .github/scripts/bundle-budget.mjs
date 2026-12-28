// Fails when the first visit downloads more JS and CSS than docs/design.md
// allows. Counts what the home page needs: the entry, the larger language and
// the page itself. The public status page has its own, much smaller budget.
// `make budget` runs it on builds made with manifests.
import { existsSync, readFileSync } from 'node:fs'
import { gzipSync } from 'node:zlib'

const dir = process.argv[2]
const read = (name) => JSON.parse(readFileSync(`${dir}/.vite/${name}.json`, 'utf8'))
const size = (file) => gzipSync(readFileSync(`${dir}/${file}`), { level: 9 }).length

function files(manifest, key, seen = new Set(), out = new Set()) {
  if (seen.has(key)) return out
  seen.add(key)
  const chunk = manifest[key]
  if (!chunk) throw new Error(`${key} is not in the bundle; update this script`)
  for (const file of [chunk.file, ...(chunk.css ?? [])]) out.add(file)
  for (const next of chunk.imports ?? []) files(manifest, next, seen, out)
  return out
}

const total = (set) => [...set].reduce((sum, file) => sum + size(file), 0)

function check(name, first, budget) {
  if (existsSync(`${dir}/theme.js`)) first.add('theme.js')
  console.log(`${name}:`)
  for (const file of first) console.log(`${String(size(file)).padStart(7)}  ${file}`)
  console.log(`${String(total(first)).padStart(7)}  of ${budget} bytes, gzip`)
  if (total(first) <= budget) return
  console.error('This is over the budget. Load something on demand, or make the case in the pull request.')
  process.exitCode = 1
}

const app = read('manifest')
const language = ['en', 'id']
  .map((l) => files(app, `src/lib/i18n/${l}.ts`))
  .reduce((a, b) => (total(a) > total(b) ? a : b))
check('home', new Set([...files(app, 'index.html'), ...language, ...files(app, 'src/pages/Home.svelte')]), 90_000)
check('status', files(read('status'), 'status.html'), 30_000)
