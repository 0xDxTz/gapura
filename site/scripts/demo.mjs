// Builds the demo of the panel (web/) for the address this site has, and puts it into dist/demo.
import { execFileSync } from 'node:child_process'
import { cpSync, existsSync } from 'node:fs'
import { fileURLToPath } from 'node:url'

const at = (path) => fileURLToPath(new URL(path, import.meta.url))
const web = at('../../web')
if (!existsSync(`${web}/node_modules`)) {
  console.error('The demo needs the dependencies of web/. Run `make site`, or `npm ci` in web/.')
  process.exit(1)
}
const base = `${(process.env.SITE_BASE || '/').replace(/\/$/, '')}/demo/`
execFileSync('npm', ['run', 'build:demo', '--', '--logLevel', 'warn'], { cwd: web, stdio: 'inherit', env: { ...process.env, DEMO_BASE: base } })
cpSync(`${web}/dist-demo`, at('../dist/demo'), { recursive: true })
console.log(`demo: dist/demo, for ${base}`)
