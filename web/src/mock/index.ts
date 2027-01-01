/**
 * A panel that lives in the browser: `npm run dev:mock` and the public demo.
 * It takes the place of the network and nothing else, so the app cannot tell.
 * It never talks to anybody: no request leaves the page.
 *
 * The address may say how to begin. All of it is read once and then removed:
 *   ?lang=en|id                     language
 *   ?theme=dark|light|system
 *   ?open=/servers/survival/files   a page, for hosts that only know index.html;
 *                                   encode it when it has a query of its own
 *   ?mock=setup|signin|user|empty|many|admin
 *                                   a scene: before the first account, signed out,
 *                                   not an admin, no servers, three hundred servers
 * A page that embeds the demo from the same origin can change the first two later:
 *   frame.contentWindow.gapuraMock.prefer({ lang: 'id', theme: 'light' })
 * and hears `{ gapura: 'ready' }` as a message once there is something to see.
 *
 * Passwords are not checked, except that "wrong" is wrong; the user sekar has
 * two-step sign-in with the code 123456. In the browser console, `gapuraMock`
 * can cut the connection or take a node away.
 */
import { i18n, type Locale } from '$lib/i18n'
import { theme, type ThemeChoice } from '$lib/theme.svelte'
import { save } from '$lib/storage'
import { match } from '$lib/router/match'
import { transport } from '$lib/api/transport'
import { adminRoutes } from './admin'
import { nodes } from './data'
import { eventWires, net, present, runners, setNode, startEngine, Wire } from './engine'
import { nowIso } from './random'
import { extraRoutes } from './extras'
import { current, Problem, rights, routes, scene, type Request as MockRequest } from './routes'
import { opening } from './opening'
import { worldRoutes } from './world'

const table = Object.entries({ ...routes, ...extraRoutes, ...adminRoutes, ...worldRoutes }).map(([key, handler]) => {
  const [method, pattern] = key.split(' ') as [string, string]
  return { method, pattern, handler }
})

const wait = (ms: number) => new Promise((resolve) => setTimeout(resolve, ms))

async function answer(method: string, target: string, raw: Blob | string | null, headers: Headers): Promise<Response> {
  await wait(40 + Math.random() * 90)
  if (net.down) throw new TypeError('network')
  const { pathname, searchParams } = new URL(target, location.href)
  const reply = (status: number, body: unknown) =>
    new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } })
  for (const route of table) {
    const params = route.method === method ? match(route.pattern, pathname) : null
    if (!params) continue
    try {
      const json = typeof raw === 'string' && headers.get('Content-Type') === 'application/json'
      const request: MockRequest = { params, query: searchParams, body: json ? JSON.parse(raw) : null, raw, headers }
      const result = await route.handler(request)
      if (result instanceof Response) return result
      return result === undefined ? new Response(null, { status: 204 }) : reply(200, result)
    } catch (e) {
      if (e instanceof Problem) return reply(e.status, { code: e.code, message: e.message, fields: e.fields })
      throw e
    }
  }
  return reply(404, { code: 'not_found', message: 'There is nothing at this address.' })
}

const root = import.meta.env.BASE_URL.replace(/\/$/, '')

interface Preferences {
  lang?: string
  theme?: string
}
function prefer({ lang, theme: look }: Preferences) {
  if (look === 'dark' || look === 'light' || look === 'system') theme.set(look satisfies ThemeChoice)
  if (lang === 'en' || lang === 'id') return i18n.set(lang satisfies Locale)
}

/** Does what the address asks for, then leaves the plain address of the page. */
function begin() {
  const wish = opening(location.href, root)
  if (!wish) return
  history.replaceState(history.state, '', wish.url)
  void prefer({ theme: wish.theme })
  if (wish.lang) {
    save('locale', wish.lang)
    // Holds even where the browser keeps nothing.
    const lang = wish.lang
    i18n.boot = () => i18n.set(lang)
  }
}

/** Tells an embedding page of the same origin when it can stop showing something else. */
function announce() {
  if (parent === window) return
  const waiting = new MutationObserver(() => {
    if (!document.querySelector('h1')) return
    waiting.disconnect()
    requestAnimationFrame(() => parent.postMessage({ gapura: 'ready' }, location.origin))
  })
  waiting.observe(document.body, { childList: true, subtree: true })
}

export function install() {
  begin()
  announce()
  startEngine(scene === 'many')

  transport.fetch = (url, init) =>
    answer(init?.method ?? 'GET', url, (init?.body as string | undefined) ?? null, new Headers(init?.headers))

  transport.upload = async (url, file, { headers, signal, onProgress }) => {
    // Slow enough to see the progress bar, whatever the size.
    for (let sent = 0; sent < 8; sent++) {
      signal?.throwIfAborted()
      onProgress?.((file.size * sent) / 8, file.size)
      await wait(Math.min(220, 20 + file.size / 40_000))
    }
    onProgress?.(file.size, file.size)
    return answer('PUT', url, file, new Headers(headers))
  }

  const admin = () => current()?.role === 'admin'
  transport.events = () =>
    new Wire(eventWires, () => present((r) => rights(r).length > 0, admin())) as unknown as EventSource

  transport.socket = (url) => {
    const runner = runners.get(match('/api/servers/:id/ws', new URL(url).pathname)?.id ?? '')
    const listening = () => runner && ['running', 'starting'].includes(runner.s.detail.state)
    if (!runner) return new Wire(new Set(), () => []) as unknown as WebSocket
    return runner.connect((text) => listening() && runner.command(text, current()!.username)) as unknown as WebSocket
  }

  // Downloads are plain links, which would leave the page: answer them from memory.
  document.addEventListener('click', (e) => {
    const link = (e.target as Element).closest?.('a')
    const path = link && new URL(link.href, location.href)
    // A page in a tab of its own is asked for in a way that every static host understands.
    if (link?.target === '_blank' && path?.origin === location.origin && path.pathname.startsWith(`${root}/`)) {
      const page = path.pathname.slice(root.length) + path.search
      if (page !== '/') link.href = `${root}/?open=${encodeURIComponent(page)}`
      return
    }
    if (!path?.pathname.startsWith('/api/')) return
    e.preventDefault()
    void answer('GET', path.href, null, new Headers()).then(async (res) => {
      const save = document.createElement('a')
      save.href = URL.createObjectURL(await res.blob())
      save.download = path.searchParams.get('path')?.split('/').pop() || 'backup.tar.zst'
      save.click()
      URL.revokeObjectURL(save.href)
    })
  })

  Object.assign(window, {
    gapuraMock: {
      prefer,
      disconnect() {
        net.down = true
        for (const wire of [...eventWires, ...[...runners.values()].flatMap((r) => [...r.wires])]) wire.cut()
      },
      reconnect() {
        net.down = false
      },
      node(id: string, online: boolean) {
        const node = nodes.find((n) => n.id === id)
        if (node) setNode(node, online)
      },
      /** Someone else saves a file; without text they delete it. */
      write(id: string, path: string, content?: string) {
        const files = runners.get(id)?.files
        if (content === undefined) files?.delete(path)
        else files?.set(path, { type: 'file', content, size: content.length, mode: '0644', modified: nowIso() })
      },
      flood(id: string, lines = 5000) {
        runners.get(id)?.print(Array.from({ length: lines }, (_, i) => `[flood] line ${i + 1} \x1b[32mok\x1b[0m \x1b[38;5;208m${'x'.repeat(i % 80)}\x1b[0m`))
      },
    },
  })
}
