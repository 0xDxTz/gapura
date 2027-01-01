import { readdirSync, readFileSync } from 'node:fs'
import { beforeAll, expect, test, vi } from 'vitest'
import { plain } from '../src/lib/console/sgr'
import { opening } from '../src/mock/opening'

type Engine = typeof import('../src/mock/engine')
type Games = typeof import('../src/mock/games')
type Data = typeof import('../src/mock/data')
let engine: Engine
let games: Games
let data: Data

beforeAll(async () => {
  vi.stubGlobal('navigator', { language: 'en', userAgent: 'test' })
  vi.stubGlobal('location', { search: '', origin: 'http://demo.example', pathname: '/', href: 'http://demo.example/' })
  vi.useFakeTimers({ now: Date.parse('2026-12-28T13:47:12Z') })
  data = await import('../src/mock/data')
  games = await import('../src/mock/games')
  engine = await import('../src/mock/engine')
  engine.startEngine(false)
  return () => void vi.useRealTimers()
})

test('the address says how the demo begins', () => {
  const at = (query: string, root = '/demo') => opening(`https://site.example${root}/${query}`, root)
  expect(at('')).toBeNull()
  expect(at('?q=rust')).toBeNull()
  expect(at('?lang=id&theme=light')).toEqual({ lang: 'id', theme: 'light', url: '/demo/' })
  expect(at('?open=/servers/survival/files&lang=en')).toMatchObject({ lang: 'en', url: '/demo/servers/survival/files' })
  expect(at('?open=%2Fservers%2Fsurvival%2Ffiles%3Fpath%3D%2Fplugins%26x%3D1')).toMatchObject({ url: '/demo/servers/survival/files?path=/plugins&x=1' })
  expect(at('servers/survival?lang=id&q=a')).toMatchObject({ url: '/demo/servers/survival?q=a' })
  expect(at('?lang=xx&theme=pink&open=https://elsewhere.example')).toEqual({ lang: undefined, theme: undefined, url: '/demo/' })
  expect(at('?open=//elsewhere.example/a')).toMatchObject({ url: '/demo/elsewhere.example/a' })
  expect(at('?open=/admin/nodes', '')).toMatchObject({ url: '/admin/nodes' })
})

test('the demo offers the catalog of the panel; if not: go run web/src/mock/catalog.go > web/src/mock/catalog.json', () => {
  const dir = new URL('../../templates/', import.meta.url)
  const real = readdirSync(dir).filter((f) => f.endsWith('.yaml')).map((f) => {
    const text = readFileSync(new URL(f, dir), 'utf8')
    const line = (key: string) => new RegExp(`^${key}: *"?(.+?)"?$`, 'm').exec(text)?.[1] ?? ''
    return [line('id'), line('name'), line('color'), Number(line('version')), line('verified') === 'true', [...text.matchAll(/^ {2}- key: (\w+)$/gm)].map((m) => m[1])]
  })
  const have = data.templates.map((t) => [t.id, t.name, t.color, t.version, t.verified, t.variables.map((v) => v.key)])
  const byId = (a: unknown[], b: unknown[]) => String(a[0]).localeCompare(String(b[0]))
  expect(have.sort(byId)).toEqual(real.sort(byId))
})

const running = () => [...engine.runners.values()].filter((r) => r.s.detail.state === 'running')

test('a game says it is ready the way its template waits for', () => {
  for (const t of data.templates) {
    const made = data.makeServer({ id: `try-${t.id}`, name: 'Try', template: t.id, node: 'n-jkt', owner: 'u-raka', state: 'offline', mem: 2048, cpuLimit: 0, disk: 0 })
    const last = games.voiceOf(t.id).boot({ detail: made.detail, players: [], max: made.max, files: new Map(), addons: [], memo: {}, every: () => false, played: () => 0, leave: () => {} }).at(-1)!
    if (t.ready.regex) expect(games.inked(plain(last), new Date(), 0), t.id).toMatch(new RegExp(t.ready.regex))
  }
})

test('the console, the player list and the clock agree', async () => {
  await vi.advanceTimersByTimeAsync(600_000)
  const everywhere = new Set<string>()
  for (const r of running()) {
    const { players, crowd } = r.s
    const times = r.lines.map((l) => l.at)
    expect(times, r.id).toEqual([...times].sort())
    if (r.lines.length > 20) expect(new Set(times).size, r.id).toBeGreaterThan(r.lines.length / 4)
    expect(times.at(-1)! <= new Date().toISOString()).toBe(true)
    for (const p of players) {
      expect(crowd).toContain(p)
      expect(everywhere.has(p), `${p} is on two servers`).toBe(false)
      everywhere.add(p)
    }
    const { stats } = r.s.detail
    if (stats?.players) expect(stats.players.names!.every((n) => crowd.includes(n))).toBe(true)
    expect(stats!.memory_mb).toBeLessThanOrEqual(r.s.detail.limits.memory_mb)
    expect(r.history).toHaveLength(60)
  }
  // Who came last according to the log is on the list, unless the log says they left again.
  const survival = engine.runners.get('survival')!
  const said = survival.lines.map((l) => plain(l.text))
  const now = new Map<string, boolean>()
  for (const line of said) {
    const found = /: (\S+) (joined|left) the game$/.exec(line)
    if (found) now.set(found[1]!, found[2] === 'joined')
  }
  expect(now.size).toBeGreaterThan(0)
  for (const [name, on] of now) expect(survival.s.players.includes(name), name).toBe(on)
})

test('every address in the demo belongs to nobody', () => {
  const lines = [...engine.runners.values()].flatMap((r) => [...r.lines.map((l) => l.text), ...r.voice.reply({ detail: r.s.detail, players: r.s.players, max: r.s.max, files: r.files, addons: [], memo: {}, every: () => false, played: () => 3, leave: () => {} }, 'status')])
  const ips = lines.flatMap((l) => l.match(/\b\d{1,3}(?:\.\d{1,3}){3}\b/g) ?? []).filter((ip) => !/^(1\.26|0\.0)\./.test(ip))
  expect(ips.length).toBeGreaterThan(20)
  for (const ip of ips) expect(ip).toMatch(/^(192\.0\.2|198\.51\.100|203\.0\.113)\./)
})

test('commands change what later commands say', async () => {
  const r = engine.runners.get('survival')!
  const ask = async (command: string) => {
    const seen = r.lines.length
    r.command(command, 'raka')
    await vi.advanceTimersByTimeAsync(200)
    return r.lines.slice(seen).filter((l) => l.stream !== 'in').map((l) => plain(l.text)).join('\n')
  }
  expect(await ask('whitelist add budi')).toContain('Added budi to the whitelist')
  expect(await ask('/whitelist list')).toContain('budi')
  expect(r.files.get('/whitelist.json')!.content).toContain('budi')
  const [victim] = r.s.players as [string]
  expect(await ask(`kick ${victim}`)).toContain(`Kicked ${victim}`)
  expect(r.s.players).not.toContain(victim)
  expect(await ask('fly me to the moon')).toContain('<--[HERE]')
})

test('a stop empties the server and a start fills it again', async () => {
  const r = engine.runners.get('survival')!
  r.power('stop')
  await vi.advanceTimersByTimeAsync(20_000)
  expect(r.s.detail.state).toBe('offline')
  expect(r.s.players).toEqual([])
  r.power('start')
  await vi.advanceTimersByTimeAsync(20_000)
  expect(r.s.detail.state).toBe('running')
  await vi.advanceTimersByTimeAsync(120_000)
  expect(r.s.players.length).toBeGreaterThan(5)
})

test('schedules and the backups they made tell the same story', () => {
  for (const r of engine.runners.values()) {
    for (const s of r.schedules) {
      if (s.enabled) expect(Date.parse(s.next_run_at!)).toBeGreaterThan(Date.now())
      expect(Date.parse(s.last_run_at!)).toBeLessThan(Date.now())
    }
    for (const b of r.backups.filter((b) => b.created_by.startsWith('schedule: '))) expect(r.schedules.map((s) => `schedule: ${s.name}`)).toContain(b.created_by)
  }
})

test('the demo shows both ways in which Bedrock keeps friends elsewhere out', async () => {
  const { current, routes } = await import('../src/mock/routes')
  expect(current()?.role).toBe('admin')
  const ask = (route: string, id: string, body = {}) => routes[route]!({ params: { id }, query: new URLSearchParams(), body } as never) as unknown
  const invite = (id: string) => ask('GET /api/servers/:id/invite', id)
  expect(invite('kelas')).toMatchObject({ problem: 'relay_game', reach: 'unlikely', relay_ready: false })
  expect(invite('pocket')).toMatchObject({ problem: 'public_ip', reach: 'unlikely', public_ip: '203.0.113.24' })
  const tell = (PUBLIC_IP: string) => ask('PATCH /api/servers/:id', 'pocket', { variables: { PUBLIC_IP } })
  tell('203.0.113.9')
  expect(invite('pocket')).toMatchObject({ problem: 'public_ip_changed' })
  tell('203.0.113.24')
  expect(invite('pocket')).toMatchObject({ problem: 'public_ip_restart', steps: ['restart'] })
  expect(() => ask('PATCH /api/servers/:id', 'pocket', { relay: true })).toThrow()
})

test('the demo knows who may join, and takes the address of a tunnel', async () => {
  const { routes } = await import('../src/mock/routes')
  const ask = (route: string, id: string, body = {}) => routes[route]!({ params: { id }, query: new URLSearchParams(), body } as never) as unknown
  const invite = (id: string) => ask('GET /api/servers/:id/invite', id)
  expect(invite('survival')).toMatchObject({ allow_list: 'on' })
  expect(invite('plots-2')).toMatchObject({ allow_list: 'off' })
  expect((invite('voice') as { allow_list?: string }).allow_list).toBeUndefined()
  const enter = (id: string, public_address: string) => ask('PATCH /api/servers/:id', id, { public_address })
  expect(enter('voice', ' ABC.joinmc.link:41234 ')).toMatchObject({ public_address: 'abc.joinmc.link:41234', address: 'abc.joinmc.link:41234' })
  expect(invite('voice')).toMatchObject({ way: 'custom', reach: 'unverified', checkable: false, steps: ['custom_try', 'custom_look'] })
  for (const bad of ['https://abc.joinmc.link', 'abc.joinmc.link:70000', 'two words.example']) expect(() => enter('voice', bad), bad).toThrow()
  enter('pocket', 'abc.joinmc.link:41234')
  expect(invite('pocket')).toMatchObject({ problem: 'custom_game', reach: 'unlikely' })
  expect(enter('pocket', '')).toMatchObject({ address: '203.0.113.24:19132' })
})

test('in the demo, too, a relay stays open next to an address of its own', async () => {
  const { routes } = await import('../src/mock/routes')
  const ask = (route: string, id: string, body = {}) => routes[route]!({ params: { id }, query: new URLSearchParams(), body } as never) as unknown
  const invite = () => ask('GET /api/servers/:id/invite', 'kelas') as { relay: boolean; way: string; beside_relay?: unknown }
  expect(invite()).toMatchObject({ relay: true, way: 'relay' })
  expect(invite().beside_relay).toBeUndefined()
  ask('PATCH /api/servers/:id', 'kelas', { public_address: 'abc.joinmc.link:41234' })
  expect(invite()).toMatchObject({ relay: true, way: 'custom', beside_relay: { address: expect.stringContaining('play.gapura.example:') } })
  ask('PATCH /api/servers/:id', 'kelas', { relay: false })
  expect(invite()).toMatchObject({ relay: false, way: 'custom' })
  expect(invite().beside_relay).toBeUndefined()
})

test('in the demo, too, nobody gets a newer world without being asked', async () => {
  const { routes } = await import('../src/mock/routes')
  const { detail } = engine.runners.get('creative')?.s ?? [...engine.runners.values()].find((r) => r.s.detail.template_id === 'minecraft-paper')!.s
  const ask = (route: string, body = {}) => routes[route]!({ params: { id: detail.id }, query: new URLSearchParams(), body } as never) as unknown
  const reinstall = (body: object) => {
    detail.state = 'offline'
    return ask('POST /api/servers/:id/reinstall', body)
  }
  detail.unknown_version = 'VERSION'
  detail.variables = { ...detail.variables, VERSION: 'latest' }
  expect(() => reinstall({ wipe: false })).toThrow(/Nobody knows/)
  expect(() => reinstall({ wipe: false, version: 'latest' })).toThrow()
  reinstall({ wipe: false, version: '1.21.11' })
  expect(detail).toMatchObject({ unknown_version: undefined, variables: { VERSION: '1.21.11' } })
  detail.unknown_version = 'VERSION'
  reinstall({ wipe: false, accept_update: true })
  expect(detail.unknown_version).toBeUndefined()
  reinstall({ wipe: false })
})
