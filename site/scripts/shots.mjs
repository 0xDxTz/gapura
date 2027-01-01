/**
 * Takes the pictures of the panel, from the demo of web/, with a clock and dice
 * that are the same on every run:
 *
 *   node scripts/shots.mjs
 *
 * Writes public/shots/<name>-<en|id>.{avif,webp} at twice the size they are
 * shown at, src/data/shots.json with their sizes and descriptions, and the
 * pictures of the README, docs/images/panel-<en|id>.webp. Needs Chrome (CHROME
 * says where, if not /usr/bin/google-chrome) and the packages of web/ and site/.
 */
import { execFileSync, spawn } from 'node:child_process'
import { createReadStream, existsSync, mkdirSync, mkdtempSync, rmSync, statSync, writeFileSync } from 'node:fs'
import { createServer } from 'node:http'
import { tmpdir } from 'node:os'
import { extname, join, normalize } from 'node:path'
import { fileURLToPath } from 'node:url'
import sharp from 'sharp'
import { withPanel } from './night.mjs'

// ---------- a browser ----------

const TYPES = { '.html': 'text/html; charset=utf-8', '.js': 'text/javascript', '.css': 'text/css', '.svg': 'image/svg+xml', '.woff2': 'font/woff2', '.json': 'application/json' }

/** Serves a directory below `base` like a static host: unknown addresses get its 404.html. */
export async function serve(dir, base = '/demo/') {
  const server = createServer((req, res) => {
    const path = decodeURIComponent(new URL(req.url, 'http://x').pathname)
    if (!path.startsWith(base)) return res.writeHead(404).end()
    let file = normalize(join(dir, path.slice(base.length)))
    if (!file.startsWith(normalize(dir))) return res.writeHead(403).end()
    if (existsSync(file) && statSync(file).isDirectory()) file = join(file, 'index.html')
    const found = existsSync(file)
    if (!found) file = join(dir, '404.html')
    res.writeHead(found ? 200 : 404, { 'Content-Type': TYPES[extname(file)] ?? 'application/octet-stream' })
    createReadStream(file).pipe(res)
  })
  await new Promise((ok) => server.listen(0, '127.0.0.1', ok))
  return { url: `http://127.0.0.1:${server.address().port}${base}`, close: () => (server.closeAllConnections(), server.close()) }
}

const sleep = (ms) => new Promise((ok) => setTimeout(ok, ms))

/** Runs before the page: time starts at `at` and runs on from there, chance comes from a seed. */
const steady = (at) => `(() => {
  const Real = Date, began = Real.now(), now = () => ${at} + Real.now() - began
  globalThis.Date = class extends Real {
    constructor(...args) { args.length ? super(...args) : super(now()) }
    static now() { return now() }
  }
  let s = 20261228
  Math.random = () => ((s = (Math.imul(s, 1664525) + 1013904223) >>> 0) / 4294967296)
})()`

/** `touch`: a phone, which cannot hover; Chrome only takes that for all its pages at once. */
export async function launch({ touch = false, binary = process.env.CHROME ?? '/usr/bin/google-chrome' } = {}) {
  const profile = mkdtempSync(join(tmpdir(), 'gapura-shots-'))
  const chrome = spawn(binary, ['--headless=new', '--remote-debugging-port=0', `--user-data-dir=${profile}`, '--no-first-run', '--no-default-browser-check', '--disable-background-networking', '--disable-component-update', '--disable-sync', '--disable-extensions', '--force-color-profile=srgb', '--font-render-hinting=none', '--hide-scrollbars', ...(touch ? [] : ['--blink-settings=primaryHoverType=2,availableHoverTypes=2,primaryPointerType=4,availablePointerTypes=4']), 'about:blank'], { stdio: ['ignore', 'ignore', 'pipe'] })
  const address = await new Promise((ok, no) => {
    const late = setTimeout(() => no(new Error('Chrome did not start within 20 seconds.')), 20_000)
    let log = ''
    chrome.stderr.on('data', (data) => {
      const found = /DevTools listening on (ws:\S+)/.exec((log += data))
      if (found) clearTimeout(late), ok(found[1])
    })
    chrome.on('exit', () => no(new Error(`Chrome ended: ${log.slice(-400)}`)))
  })
  const socket = new WebSocket(address)
  await new Promise((ok, no) => ((socket.onopen = ok), (socket.onerror = no)))
  let id = 0
  const waiting = new Map()
  const listeners = new Set()
  socket.onmessage = ({ data }) => {
    const message = JSON.parse(data)
    if (!message.id) return listeners.forEach((hear) => hear(message))
    const { ok, no } = waiting.get(message.id)
    waiting.delete(message.id)
    message.error ? no(new Error(message.error.message)) : ok(message.result)
  }
  const send = (method, params = {}, sessionId) =>
    new Promise((ok, no) => {
      waiting.set(++id, { ok, no })
      socket.send(JSON.stringify({ id, method, params, sessionId }))
    })

  /** A page of its own, with nothing remembered from the others. */
  async function open(url, { width = 1440, height = 900, scale = 2, dark = true, locale = 'en-GB', at = Date.parse('2026-12-28T20:47:12+07:00'), zone = 'Asia/Jakarta' } = {}) {
    const { browserContextId } = await send('Target.createBrowserContext')
    const { targetId } = await send('Target.createTarget', { url: 'about:blank', browserContextId })
    const { sessionId } = await send('Target.attachToTarget', { targetId, flatten: true })
    const page = (method, params) => send(method, params, sessionId)
    /** Whatever went wrong or out: errors, and requests to other hosts. */
    const trouble = []
    const home = new URL(url).origin
    listeners.add(({ sessionId: from, method, params }) => {
      if (from !== sessionId) return
      if (method === 'Runtime.exceptionThrown') trouble.push(params.exceptionDetails.exception?.description ?? params.exceptionDetails.text)
      if (method === 'Runtime.consoleAPICalled' && /error|warning/.test(params.type)) trouble.push(params.args.map((a) => a.value ?? a.description).join(' '))
      if (method === 'Network.requestWillBeSent' && !params.request.url.startsWith(home) && !/^(data|blob|about):/.test(params.request.url)) trouble.push(`Request to ${params.request.url}`)
    })
    await Promise.all([page('Page.enable'), page('Runtime.enable'), page('Network.enable')])
    await page('Emulation.setDeviceMetricsOverride', { width, height, deviceScaleFactor: scale, mobile: touch })
    if (touch) await page('Emulation.setTouchEmulationEnabled', { enabled: true })
    await page('Emulation.setEmulatedMedia', { features: [{ name: 'prefers-reduced-motion', value: 'reduce' }, { name: 'prefers-color-scheme', value: dark ? 'dark' : 'light' }] })
    await page('Emulation.setTimezoneOverride', { timezoneId: zone })
    await page('Emulation.setLocaleOverride', { locale })
    await page('Page.addScriptToEvaluateOnNewDocument', { source: steady(at) })
    await page('Page.navigate', { url })

    const run = async (expression) => {
      const { result, exceptionDetails } = await page('Runtime.evaluate', { expression, awaitPromise: true, returnByValue: true, userGesture: true })
      if (exceptionDetails) throw new Error(exceptionDetails.exception?.description ?? exceptionDetails.text)
      return result.value
    }
    /** Waits until an expression is true. */
    const until = async (expression, ms = 15_000) => {
      for (const end = Date.now() + ms; Date.now() < end; await sleep(60)) if (await run(expression).catch(() => false)) return
      throw new Error(`Waited in vain for ${expression} on ${await run('location.href')}`)
    }
    return {
      run, until, sleep, trouble, send: page,
      /** A PNG of what is on screen, or of `clip`. */
      shot: async (clip) => Buffer.from((await page('Page.captureScreenshot', { format: 'png', ...(clip && { clip: { ...clip, scale: 1 } }) })).data, 'base64'),
      close: () => send('Target.disposeBrowserContext', { browserContextId }),
    }
  }

  return {
    open,
    async close() {
      chrome.removeAllListeners('exit')
      const gone = new Promise((ok) => chrome.on('exit', ok))
      await send('Browser.close').catch(() => {})
      await Promise.race([gone, sleep(3000).then(() => chrome.kill('SIGKILL'))])
      socket.close()
      rmSync(profile, { recursive: true, force: true, maxRetries: 5, retryDelay: 200 })
    },
  }
}

// ---------- the pictures ----------

/** The page of a server, always in the dark theme. The heights let the console begin with a whole line. */
const PAGE = '/servers/survival'
const alt = {
  en: 'The page of a Minecraft server in Gapura: console, processor, memory, disk and the players who are on.',
  id: 'Halaman server Minecraft di Gapura: konsol, prosesor, memori, disk, dan pemain yang sedang online.',
}
const SHOTS = {
  server: { width: 1340, height: 867, alt },
  'phone-server': { width: 390, height: 840, alt },
}

const at = (path) => fileURLToPath(new URL(path, import.meta.url))

async function main() {
  const demo = mkdtempSync(join(tmpdir(), 'gapura-demo-'))
  mkdirSync(at('../public/shots/'), { recursive: true })
  let host
  try {
    execFileSync('npx', ['vite', 'build', '--mode', 'demo', '--outDir', demo, '--emptyOutDir', '--logLevel', 'error'], { cwd: at('../../web/'), env: { ...process.env, DEMO_BASE: '/demo/' }, stdio: 'inherit' })
    host = await serve(demo)
    for (const [name, size] of Object.entries(SHOTS)) {
      const chrome = await launch({ touch: name.startsWith('phone') })
      try {
        for (const lang of ['en', 'id']) await take(chrome, host.url, name, size, lang)
      } finally {
        await chrome.close()
      }
    }
  } finally {
    host?.close()
    rmSync(demo, { recursive: true, force: true })
  }
  writeFileSync(at('../src/data/shots.json'), `${JSON.stringify(SHOTS, null, 2)}\n`)
}

async function take(chrome, url, name, { width, height }, lang) {
  const p = await chrome.open(`${url}?lang=${lang}&theme=dark&open=${encodeURIComponent(PAGE)}`, { width, height, locale: lang === 'id' ? 'id-ID' : 'en-GB' })
  await p.until(`document.querySelector('h1') && !document.querySelector('[aria-busy=true]')`)
  await p.run('document.fonts.ready.then(() => 0)')
  await p.sleep(900)
  await p.run('document.activeElement?.blur()')
  await p.sleep(250)
  const png = await p.shot()
  if (p.trouble.length) throw new Error(`${name}: ${p.trouble.join('; ')}`)
  await p.close()

  const base = at(`../public/shots/${name}-${lang}`)
  const webp = await sharp(png).webp({ quality: 72, effort: 6, smartSubsample: true }).toFile(`${base}.webp`)
  // A screen full of text weighs more; it may be packed tighter, which on flat colours nobody sees.
  // Without 4:4:4 the edges of coloured text blur.
  let avif
  for (const quality of [50, 42, 36]) {
    avif = await sharp(png).avif({ quality, effort: 4, chromaSubsampling: '4:4:4' }).toFile(`${base}.avif`)
    if (avif.size <= 90_000) break
  }
  console.log(`${name}-${lang}`.padEnd(20), `avif ${Math.round(avif.size / 1000)} kB`.padEnd(14), `webp ${Math.round(webp.size / 1000)} kB`)

  if (name === 'server') {
    const picture = await withPanel(png, { width: 1600, height: 1000, open: 455, sun: 190, panel: { width: 1290, top: 130 } })
    await sharp(picture).webp({ quality: 86, effort: 6, smartSubsample: true }).toFile(at(`../../docs/images/panel-${lang}.webp`))
  }
}

if (process.argv[1] === fileURLToPath(import.meta.url)) await main()
