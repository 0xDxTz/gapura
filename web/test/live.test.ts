import { beforeAll, expect, test, vi } from 'vitest'
import type { Backup, Frame, ServerDetail } from '$lib/api'
import { i18n } from '$lib/i18n'
import { en } from '$lib/i18n/en'
import { activity } from '$lib/i18n/en.activity'
import { tabs } from '$lib/i18n/en.tabs'
import type { Messages } from '$lib/i18n/i18n.svelte'
import { transport } from '$lib/api/transport'
import { events } from '$lib/live/events.svelte'
import { OpenServer } from '$lib/live/server.svelte'
import { servers } from '$lib/live/servers.svelte'
import { session } from '$lib/live/session.svelte'
import { allowed } from '$lib/server/power'

class Socket {
  onopen = null
  onclose: (() => void) | null = null
  onerror: (() => void) | null = null
  onmessage: ((e: { data: string }) => void) | null = null
  close() {}
  tell = (frame: Frame) => this.onmessage?.({ data: JSON.stringify(frame) })
}

beforeAll(() => {
  i18n.messages = { ...en, ...tabs, ...activity } as Messages
  const target = { addEventListener() {}, removeEventListener() {}, hidden: false }
  vi.stubGlobal('addEventListener', () => {})
  vi.stubGlobal('removeEventListener', () => {})
  vi.stubGlobal('document', target)
  vi.stubGlobal('location', { protocol: 'http:', host: 'panel' })
  vi.stubGlobal('WebSocket', Socket)
})

test('what depends on the state is read again, whichever channel tells of the change first', async () => {
  const [all, own] = [new Socket(), new Socket()]
  let detail = { id: 's', name: 'S', state: 'running', permissions: ['console.read'], restart_needed: true } as unknown as ServerDetail
  transport.events = () => all as unknown as EventSource
  transport.socket = () => own as unknown as WebSocket
  transport.fetch = vi.fn(async () => new Response(JSON.stringify(detail)))

  events.start()
  const server = new OpenServer('s')
  server.open()
  await vi.waitFor(() => expect(server.detail?.restart_needed).toBe(true))
  expect(servers.get('s')).toBe(server.live)

  detail = { ...detail, state: 'starting', restart_needed: false }
  all.tell({ type: 'state', server_id: 's', state: 'starting' })
  own.tell({ type: 'state', state: 'starting' })
  await vi.waitFor(() => expect(server.detail?.restart_needed).toBe(false))
  expect(transport.fetch).toHaveBeenCalledTimes(2)

  // The panel hangs up when it takes the console away; the page must not try again for ever.
  own.onclose?.()
  expect(server.status).toBe('lost')
  detail = { ...detail, permissions: ['power'] }
  all.tell({ type: 'server_created', server_id: 's' })
  await vi.waitFor(() => expect(server.live?.can('console.read')).toBe(false))
  expect(server.status).toBe(events.status)
})

test('a restore and a deleted backup are known to every page of the server', async () => {
  const [all, own] = [new Socket(), new Socket()]
  const detail = { id: 'b', name: 'B', state: 'offline', busy: 'restore', permissions: ['console.read', 'power'] } as unknown as ServerDetail
  transport.events = () => all as unknown as EventSource
  transport.socket = () => own as unknown as WebSocket
  transport.fetch = vi.fn(async () => new Response(JSON.stringify(detail)))
  events.stop()
  events.start()
  const server = new OpenServer('b')
  server.open()
  await vi.waitFor(() => expect(server.live?.phase).toBe('restoring')) // straight after a reload
  expect(allowed(server.live!)).toEqual([])

  all.tell({ type: 'state', server_id: 'b', state: 'offline' })
  expect(server.live!.phase).toBe('offline')
  expect(allowed(server.live!)).toEqual(['start'])
  all.tell({ type: 'state', server_id: 'b', state: 'offline', busy: 'restore' })
  expect(server.live!.phase).toBe('restoring')

  const seen: [string, boolean][] = []
  server.onBackup((backup, gone) => seen.push([backup.id, gone]))
  own.tell({ type: 'backup', backup: { id: 'new' } as Backup })
  own.tell({ type: 'backup_deleted', backup: { id: 'old' } as Backup })
  expect(seen).toEqual([['new', false], ['old', true]])
})

test('a game that does not listen on its port is not simply running', async () => {
  const all = new Socket()
  const detail = { id: 'c', name: 'C', state: 'running', closed_port: 19132, permissions: ['console.read', 'power'] } as unknown as ServerDetail
  transport.events = () => all as unknown as EventSource
  transport.socket = () => new Socket() as unknown as WebSocket
  transport.fetch = vi.fn(async () => new Response(JSON.stringify(detail)))
  events.stop()
  events.start()
  const server = new OpenServer('c')
  server.open()
  await vi.waitFor(() => expect(server.live?.phase).toBe('closed'))
  expect(allowed(server.live!)).toEqual(['stop', 'restart', 'kill'])
  all.tell({ type: 'state', server_id: 'c', state: 'running' })
  expect(server.live!.phase).toBe('running')
  all.tell({ type: 'state', server_id: 'c', state: 'running', closed_port: 19132 })
  expect(server.live!.phase).toBe('closed')
  all.tell({ type: 'state', server_id: 'c', state: 'stopping' })
  expect(server.live!.phase).toBe('stopping')
})

test('a move to another node is followed to its end', async () => {
  const own = new Socket()
  const transfer = { to_node_id: 'n2', to_node_name: 'two', state: 'copying', percent: 40, started_at: '' }
  let detail = { id: 'm', name: 'M', node_id: 'n1', state: 'offline', busy: 'transfer', transfer, permissions: ['console.read', 'power'] } as unknown as ServerDetail
  transport.events = () => new Socket() as unknown as EventSource
  transport.socket = () => own as unknown as WebSocket
  transport.fetch = vi.fn(async () => new Response(JSON.stringify(detail)))
  const server = new OpenServer('m')
  server.open()
  await vi.waitFor(() => expect(server.live?.phase).toBe('moving'))
  expect(allowed(server.live!)).toEqual([])
  own.tell({ type: 'transfer', transfer: { ...transfer, state: 'cancelled' } })
  expect(server.detail?.transfer).toBeUndefined()

  detail = { ...detail, node_id: 'n2', state: 'running', busy: '', transfer: undefined }
  own.tell({ type: 'transfer' })
  await vi.waitFor(() => expect(server.detail?.node_id).toBe('n2'))
})

test('a session that ended elsewhere shows the sign-in page, a dead connection does not', async () => {
  const all = new Socket()
  const answer = (body: unknown, status = 200) => new Response(JSON.stringify(body), { status })
  transport.events = () => all as unknown as EventSource
  transport.fetch = vi.fn(async (url) => answer(url.includes('bootstrap') ? { name: 'Gapura', user: { id: 'u', role: 'user' } } : []))
  events.stop()
  await session.boot()
  await vi.waitFor(() => expect(all.onerror).not.toBeNull())

  transport.fetch = vi.fn(async () => Promise.reject(new TypeError('network')))
  all.onerror?.()
  await vi.waitFor(() => expect(transport.fetch).toHaveBeenCalled())
  expect(session.user).not.toBeNull()

  transport.fetch = vi.fn(async () => answer({ code: 'unauthorized', message: 'Sign in.' }, 401))
  await vi.waitFor(() => expect(all.onerror).not.toBeNull(), 3000) // it tried again
  all.onerror?.()
  await vi.waitFor(() => expect(session.expired).toBe(true))
  expect(session.user).toBeNull()
})
