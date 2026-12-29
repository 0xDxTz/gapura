/**
 * Takes the pictures of the panel, from the demo of web/, with a clock and dice
 * that are the same on every run:
 *
 *   node scripts/shots.mjs                 everything
 *   node scripts/shots.mjs home console    only these
 *
 * Writes public/shots/<name>-<dark|light>-<en|id>.{avif,webp} at twice the size
 * they are shown at, src/data/shots.json with their sizes and descriptions, and
 * the PNGs of docs/images. Needs Chrome (CHROME says where, if not
 * /usr/bin/google-chrome) and the packages of web/ and site/.
 */
import { execFileSync, spawn } from 'node:child_process'
import { createReadStream, existsSync, mkdirSync, mkdtempSync, rmSync, statSync, writeFileSync } from 'node:fs'
import { createServer } from 'node:http'
import { tmpdir } from 'node:os'
import { extname, join, normalize } from 'node:path'
import { fileURLToPath } from 'node:url'
import sharp from 'sharp'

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
    const press = async (x, y) => {
      for (const type of ['mousePressed', 'mouseReleased']) await page('Input.dispatchMouseEvent', { type, x, y, button: 'left', clickCount: 1 })
    }
    return {
      run, until, sleep, trouble, press, send: page,
      type: (text) => page('Input.insertText', { text }),
      key: async (key, code = key) => {
        for (const type of ['keyDown', 'keyUp']) await page('Input.dispatchKeyEvent', { type, key, code, windowsVirtualKeyCode: { Enter: 13, Escape: 27, Tab: 9 }[key], text: key === 'Enter' && type === 'keyDown' ? '\r' : undefined })
      },
      /** Clicks the first visible thing with this text, among links, buttons, options and the like. */
      click: async (text, among = 'a,button,[role=menuitem],[role=menuitemradio],[role=tab],[role=switch],[role=option],label,summary') => {
        const find = `[...document.querySelectorAll(${JSON.stringify(among)})].filter((e) => e.checkVisibility() && ((e.getAttribute('aria-label') || '').trim() === ${JSON.stringify(text)} || e.textContent.replace(/\\s+/g, ' ').trim().includes(${JSON.stringify(text)}))).sort((a, b) => a.textContent.length - b.textContent.length)[0]`
        await until(`!!(${find})`)
        const { x, y } = await run(`(() => { const e = ${find}; e.scrollIntoView({ block: 'nearest' }); const r = e.getBoundingClientRect(); return { x: r.x + r.width / 2, y: r.y + r.height / 2 } })()`)
        await press(x, y)
      },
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

const say = (lang, en, id) => (lang === 'id' ? id : en)

/** Lets a line of the console begin exactly at the upper edge. */
const alignLog = `(() => {
  const box = document.querySelector('[role=log]'), body = box.firstElementChild, top = box.getBoundingClientRect().top
  const cut = [...box.querySelectorAll('.line')].map((l) => l.getBoundingClientRect()).find((r) => r.top < top && r.bottom > top + 0.5)
  body.style.transition = 'none'
  if (cut) body.style.marginBottom = cut.bottom - top + 'px'
  box.scrollTop = box.scrollHeight
})()`

async function talkToConsole(p, lang) {
  for (const command of ['list', say(lang, 'say Build night at nine, meet at /warp hub', 'say Malam membangun jam sembilan, kumpul di /warp hub')]) {
    await p.run(`document.querySelector('[role=log]').closest('section, div:has(form)').querySelector('form input').focus()`)
    await p.type(command)
    await p.key('Enter')
    await p.sleep(350)
  }
  await p.run(alignLog)
}

const SHOTS = {
  home: {
    page: '/', height: 940,
    alt: {
      en: 'The server list of Gapura: nine servers on two machines with their state, players, processor and memory use.',
      id: 'Daftar server di Gapura: sembilan server di dua mesin, lengkap dengan status, pemain, serta pemakaian prosesor dan memori.',
    },
  },
  console: {
    page: '/servers/survival', prepare: talkToConsole,
    alt: {
      en: 'The console of a Minecraft server: players chat and join, a command and its answer, and beside it processor, memory, disk and who is online.',
      id: 'Konsol server Minecraft: obrolan pemain, perintah beserta jawabannya, dan di sampingnya prosesor, memori, disk, serta siapa yang sedang online.',
    },
  },
  files: {
    page: '/servers/survival/files?path=/plugins',
    alt: {
      en: 'The files of a server: the plugins folder with sizes and dates, and buttons for SFTP, new files and uploads.',
      id: 'Berkas sebuah server: folder plugins dengan ukuran dan tanggalnya, serta tombol untuk SFTP, berkas baru, dan unggah.',
    },
  },
  plugins: {
    page: '/servers/survival/addons', wait: `document.body.innerText.includes('5.5.21')`,
    alt: {
      en: 'Installed plugins of a Paper server. Two of them have an update, one is switched off.',
      id: 'Plugin yang terpasang di server Paper. Dua di antaranya punya pembaruan, satu dimatikan.',
    },
  },
  'plugins-list': {
    page: '/servers/survival/addons', width: 720, height: 540, wait: `document.body.innerText.includes('5.5.21')`,
    // Out of a taller window, from a little above "Installed", so that the bar of the narrow layout stays out of it.
    window: 1100, from: `document.querySelector('main [role=radiogroup]').getBoundingClientRect().top - 14`,
    alt: {
      en: 'A list of installed plugins with their versions, a button to update LuckPerms and CoreProtect, and a switch for each.',
      id: 'Daftar plugin terpasang beserta versinya, tombol untuk memperbarui LuckPerms dan CoreProtect, dan sakelar untuk tiap plugin.',
    },
  },
  backups: {
    page: '/servers/survival/backups',
    alt: {
      en: 'Nine backups of a server: a week of nightly ones on the node and two locked ones in a storage bucket, each with a button to restore it.',
      id: 'Sembilan cadangan sebuah server: cadangan tiap malam selama seminggu di node dan dua yang dikunci di bucket, masing-masing dengan tombol pulihkan.',
    },
  },
  status: {
    page: '/status/survival',
    alt: {
      en: 'The public page of a server: it is online, eleven of sixty players are on, and the address to join can be copied.',
      id: 'Halaman publik sebuah server: sedang online, sebelas dari enam puluh pemain bermain, dan alamatnya bisa disalin.',
    },
  },
  create: {
    page: '/servers/new', height: 872,
    alt: {
      en: 'Choosing a game for a new server: Paper, Bedrock, Fabric and other kinds of Minecraft, then Factorio, Palworld, Rust, Valheim and more.',
      id: 'Memilih game untuk server baru: Paper, Bedrock, Fabric, dan jenis Minecraft lain, lalu Factorio, Palworld, Rust, Valheim, dan lainnya.',
    },
  },
  'phone-home': {
    page: '/', phone: true,
    alt: {
      en: 'The server list on a phone.',
      id: 'Daftar server di ponsel.',
    },
  },
  'phone-console': {
    page: '/servers/survival', phone: true, prepare: talkToConsole,
    alt: {
      en: 'The console of a server on a phone, with the line for commands at the bottom.',
      id: 'Konsol sebuah server di ponsel, dengan baris perintah di bagian bawah.',
    },
  },
}
/** The pictures of the README. */
const DOCS = { home: 'home-dark', console: 'console-dark', plugins: 'plugins-dark', status: 'status-dark' }

const at = (path) => fileURLToPath(new URL(path, import.meta.url))
const sizeOf = ({ phone, width = phone ? 390 : 1440, height = phone ? 844 : 900 }) => ({ width, height })

async function main(names) {
  const unknown = names.filter((n) => !(n in SHOTS))
  if (unknown.length) throw new Error(`There is no ${unknown.join(', ')}. Known: ${Object.keys(SHOTS).join(', ')}.`)
  const wanted = Object.entries(SHOTS).filter(([name]) => !names.length || names.includes(name))

  const demo = mkdtempSync(join(tmpdir(), 'gapura-demo-'))
  const out = at('../public/shots/')
  mkdirSync(out, { recursive: true })
  let host
  try {
    execFileSync('npx', ['vite', 'build', '--mode', 'demo', '--outDir', demo, '--emptyOutDir', '--logLevel', 'error'], { cwd: at('../../web/'), env: { ...process.env, DEMO_BASE: '/demo/' }, stdio: 'inherit' })
    host = await serve(demo)
    for (const phone of [false, true]) {
      const group = wanted.filter(([, shot]) => !!shot.phone === phone)
      if (!group.length) continue
      const chrome = await launch({ touch: phone })
      try {
        for (const [name, shot] of group) for (const theme of ['dark', 'light']) for (const lang of ['en', 'id']) await take(chrome, host.url, out, name, shot, theme, lang)
      } finally {
        await chrome.close()
      }
    }
  } finally {
    host?.close()
    rmSync(demo, { recursive: true, force: true })
  }

  const file = at('../src/data/shots.json')
  mkdirSync(at('../src/data/'), { recursive: true })
  writeFileSync(file, `${JSON.stringify(Object.fromEntries(Object.entries(SHOTS).map(([name, shot]) => [name, { ...sizeOf(shot), alt: shot.alt }])), null, 2)}\n`)
}

async function take(chrome, url, out, name, shot, theme, lang) {
  const { width, height } = sizeOf(shot)
  const p = await chrome.open(`${url}?lang=${lang}&theme=${theme}&open=${encodeURIComponent(shot.page)}`, { width, height: shot.window ?? height, dark: theme === 'dark', locale: say(lang, 'en-GB', 'id-ID') })
  await p.until(`document.querySelector('h1') && !document.querySelector('[aria-busy=true]')`)
  if (shot.wait) await p.until(shot.wait)
  await p.run('document.fonts.ready.then(() => 0)')
  await p.sleep(900)
  await shot.prepare?.(p, lang)
  await p.run('document.activeElement?.blur()')
  await p.sleep(250)
  const png = await p.shot(shot.from && { x: 0, y: await p.run(shot.from), width, height })
  if (p.trouble.length) throw new Error(`${name}: ${p.trouble.join('; ')}`)
  await p.close()

  const base = join(out, `${name}-${theme}-${lang}`)
  const webp = await sharp(png).webp({ quality: 72, effort: 6, smartSubsample: true }).toFile(`${base}.webp`)
  // A screen full of text weighs more; it may be packed tighter, which on flat colours nobody sees.
  // Without 4:4:4 the edges of coloured text blur.
  let avif
  for (const quality of [50, 42, 36]) {
    avif = await sharp(png).avif({ quality, effort: 4, chromaSubsampling: '4:4:4' }).toFile(`${base}.avif`)
    if (avif.size <= 90_000) break
  }
  console.log(`${name}-${theme}-${lang}`.padEnd(28), `avif ${Math.round(avif.size / 1000)} kB`.padEnd(14), `webp ${Math.round(webp.size / 1000)} kB`)
  if (DOCS[name] && theme === 'dark' && lang === 'en') await sharp(png).png({ palette: true, quality: 92, effort: 10 }).toFile(at(`../../docs/images/${DOCS[name]}.png`))
}

if (process.argv[1] === fileURLToPath(import.meta.url)) await main(process.argv.slice(2))
