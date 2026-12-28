/**
 * A panel that lives in the browser: `npm run dev:mock` and the public demo.
 * It takes the place of the network and nothing else, so the app cannot tell.
 *
 * Start scenes: ?mock=setup, signin, user (not an admin), empty (no servers),
 * many (three hundred servers).
 * Passwords are not checked, except that "wrong" is wrong; the user sekar has
 * two-step sign-in with the code 123456. In the browser console, `gapuraMock`
 * can cut the connection or take a node away.
 */
import { match } from '$lib/router/match'
import { transport } from '$lib/api/transport'
import { adminRoutes } from './admin'
import { nodes } from './data'
import { broadcast, eventWires, net, present, runners, startEngine, Wire } from './engine'
import { nowIso } from './random'
import { extraRoutes } from './extras'
import { current, Problem, rights, routes, scene, type Request as MockRequest } from './routes'

const table = Object.entries({ ...routes, ...extraRoutes, ...adminRoutes }).map(([key, handler]) => {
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

export function install() {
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
      disconnect() {
        net.down = true
        for (const wire of [...eventWires, ...[...runners.values()].flatMap((r) => [...r.wires])]) wire.cut()
      },
      reconnect() {
        net.down = false
      },
      node(id: string, online: boolean) {
        const node = nodes.find((n) => n.id === id)
        if (!node) return
        node.online = online
        broadcast({ type: 'node', node_id: id, online })
        for (const r of runners.values()) if (r.s.detail.node_id === id) r.setState(online ? 'offline' : 'unknown')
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
