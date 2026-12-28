/**
 * Runs the mock servers: states change, consoles talk, stats drift, and every
 * open "connection" hears about it the way a real panel would tell it.
 */
import type { Activity, Addon, Backup, ConsoleLine, Database, Frame, Member, Node, PowerAction, Schedule, ServerStats, State } from '$lib/api'
import { activity, addCrowd, makeBackups, makeFiles, makeMembers, makeSchedules, NAMES, nodes, record, servers, users, type MockFile, type MockServer } from './data'
import { makeAddons, makeDatabases } from './extras'
import { rights } from './routes'
import { failedInstall, installLog, voiceOf } from './games'
import { ago, between, int, newId, nowIso, pick, random } from './random'

const TICK = 2000
const KEEP = 600
/** Servers their owner shares with others. */
const SHARED = ['survival', 'kampung', 'rust-main']

/** Looks like an EventSource or a WebSocket to the app. */
export class Wire {
  onopen: ((e: unknown) => void) | null = null
  onerror: ((e: unknown) => void) | null = null
  onmessage: ((e: { data: string }) => void) | null = null
  onclose: ((e: unknown) => void) | null = null
  open = false

  constructor(
    private readonly set: Set<Wire>,
    /** Frames that describe the present, sent on connect. */
    private readonly greet: () => Frame[],
    private readonly received: (frame: Frame) => void = () => {},
  ) {
    setTimeout(() => {
      if (net.down) return this.onerror?.({})
      this.open = true
      this.set.add(this)
      this.onopen?.({})
      for (const frame of this.greet()) this.deliver(frame)
    }, 60)
  }
  deliver(frame: Frame) {
    if (this.open) this.onmessage?.({ data: JSON.stringify(frame) })
  }
  send(data: string) {
    this.received(JSON.parse(data) as Frame)
  }
  close() {
    this.open = false
    this.set.delete(this)
  }
  cut() {
    this.close()
    this.onerror?.({})
  }
}

export const net = { down: false }
export const eventWires = new Set<Wire>()

export class Runner {
  readonly wires = new Set<Wire>()
  lines: ConsoleLine[] = []
  files: Map<string, MockFile>
  backups: Backup[]
  schedules: Schedule[] = makeSchedules()
  members: Member[]
  databases: Database[]
  addons: Addon[]
  /** When what the game loads last changed. */
  addonsAt = 0
  history: ServerStats[] = []
  busySchedules = new Set<string>()
  #run = Date.now() - 1000
  #seq = 0
  #job = 0
  #cpu: number

  constructor(readonly s: MockServer) {
    this.members = SHARED.includes(s.detail.id) ? makeMembers() : []
    this.files = makeFiles(s.detail.template_id)
    this.backups = makeBackups(s.disk)
    this.databases = makeDatabases(s.detail)
    this.addons = makeAddons(s.detail)
    this.#cpu = s.cpu
    this.#past()
  }

  get id() {
    return this.s.detail.id
  }
  get voice() {
    return voiceOf(this.s.detail.template_id)
  }

  /** Fills console and stats with a believable past. */
  #past() {
    const { state } = this.s.detail
    const old = (texts: string[], stream = 'out', from = 6) =>
      this.lines.push(...texts.map((text, i) => this.#line(stream, text, ago(from - (i * from) / (texts.length + 1)))))
    if (state === 'installing') return this.install(false, 6)
    if (state === 'install_failed') {
      old(failedInstall)
      this.lines.push(this.#line('sys', 'Installation failed with exit code 8', ago(0)))
    } else if (state === 'starting') this.start()
    else if (state !== 'unknown' && !this.s.detail.suspended) {
      this.lines.push(this.#line('sys', 'Server started', ago(60)))
      old(this.voice.boot, 'out', 59)
      if (state === 'running' || state === 'crashed') old(Array.from({ length: 90 }, () => this.voice.chatter(this.s.players)), 'out', 50)
      if (state === 'crashed') {
        old(this.voice.crash ?? [], 'err', 12)
        this.lines.push(this.#line('sys', 'Server crashed (signal 6). It crashed 3 times in 10 minutes, so it stays off.', ago(12)))
      }
    }
    if (state === 'running') for (let i = 45; i > 0; i--) this.history.push(this.#sample(new Date(Date.now() - i * TICK)))
    else if (state !== 'unknown') this.history.push({ ...this.#sample(new Date()), cpu_percent: 0, memory_mb: 0, processes: 0, uptime_seconds: 0, players: undefined })
    this.s.detail.stats = this.history.at(-1)
  }

  #line(stream: string, text: string, at = nowIso()): ConsoleLine {
    return { seq: ++this.#seq, run: this.#run, stream, text, at }
  }

  #sample(at: Date): ServerStats {
    const { s } = this
    const limit = s.detail.limits
    this.#cpu += (s.cpu - this.#cpu) * 0.15 + between(-1, 1) * s.cpu * 0.16
    const warm = Math.min(1, (at.getTime() - s.since) / 45_000)
    return {
      cpu_percent: Math.round(Math.max(1, Math.min(this.#cpu * (s.detail.state === 'starting' ? 1.6 : 1), limit.cpu_percent || 800)) * 10) / 10,
      memory_mb: Math.round(Math.min(s.memory * (0.35 + 0.65 * warm) * (1 + between(-0.008, 0.012)), limit.memory_mb)),
      disk_mb: s.disk,
      processes: int(1, 4),
      uptime_seconds: Math.max(0, Math.round((at.getTime() - s.since) / 1000)),
      players: s.detail.state === 'running' && s.detail.template.query ? { online: s.players.length, max: s.max, names: s.players.slice(0, 12) } : undefined,
      at: at.toISOString(),
    }
  }

  // ---- talking to the browser ----

  print(texts: string | string[], stream = 'out', type = 'line') {
    const lines = [texts].flat().map((text) => this.#line(stream, text))
    this.lines = [...this.lines, ...lines].slice(-KEEP)
    this.#tell({ type, lines })
  }

  #tell(frame: Frame) {
    for (const wire of this.wires) wire.deliver(frame)
  }

  setState(state: State) {
    this.s.detail.state = state
    if (state === 'offline' || state === 'crashed') this.s.detail.restart_needed = false
    this.#tellState()
  }

  tellTransfer(transfer = this.s.detail.transfer) {
    this.#tell({ type: 'transfer', transfer: transfer && { ...transfer } })
  }

  tellAddons() {
    this.#tell({ type: 'addons' })
  }

  /** Whether the person looking at the demo may do this here. */
  canWrite(perm: string): boolean {
    return rights(this).includes(perm)
  }

  setBusy(busy: string) {
    this.s.detail.busy = busy
    this.#tellState()
  }

  #tellState() {
    const { state, busy } = this.s.detail
    this.#tell({ type: 'state', state, busy })
    broadcast({ type: 'state', server_id: this.id, state, busy })
  }

  tellBackup(backup: Backup) {
    this.#tell({ type: 'backup', backup: { ...backup } })
  }

  tellDeleted(backup: Backup) {
    this.#tell({ type: 'backup_deleted', backup })
  }

  tellRestored(backup: Backup) {
    this.#tell({ type: 'restore', backup: { ...backup } })
  }

  connect(command: (text: string) => void): Wire {
    return new Wire(
      this.wires,
      () => [{ type: 'hello', state: this.s.detail.state, busy: this.s.detail.busy, stats: this.s.detail.stats, lines: this.lines }],
      (frame) => frame.type === 'command' && command(frame.command ?? ''),
    )
  }

  tick() {
    const { detail } = this.s
    if (detail.state !== 'running' && detail.state !== 'starting') return
    if (detail.state === 'running') this.#crowd()
    const stats = this.#sample(new Date())
    detail.stats = stats
    this.history = [...this.history, stats].slice(-60)
    this.#tell({ type: 'stats', stats })
    broadcast({ type: 'stats', server_id: this.id, stats })
    const lively = 0.18 + Math.min(0.5, this.s.players.length / 60)
    if (detail.state === 'running' && random() < lively) this.print(this.voice.chatter(this.s.players))
  }

  #crowd() {
    if (random() > 0.03 || !this.s.detail.template.query) return
    const { players } = this.s
    if (random() < 0.5 && players.length > 1) players.splice(int(0, players.length - 1), 1)
    else if (players.length < this.s.max) {
      const name = pick(NAMES.filter((n) => !players.includes(n)))
      if (name) players.push(name)
    }
  }

  // ---- doing things ----

  /** Runs steps with pauses; a later job (kill, for one) cancels an earlier one. */
  #script(steps: [ms: number, run: () => void][]) {
    const job = ++this.#job
    let wait = 0
    for (const [ms, run] of steps) {
      wait += ms
      setTimeout(() => job === this.#job && run(), wait)
    }
  }

  power(action: PowerAction) {
    if (action === 'start') this.start()
    else if (this.s.detail.state === 'sleeping') this.setState('offline')
    else if (action === 'kill') this.#end('Server killed')
    else this.#stop(action === 'restart')
  }

  start() {
    this.#run = Date.now()
    this.#seq = 0
    this.s.since = Date.now()
    this.history = []
    this.setState('starting')
    this.print('Server started', 'sys')
    this.#script([
      ...this.voice.boot.map((text, i): [number, () => void] => [i ? int(60, 420) : 400, () => this.print(text)]),
      [500, () => this.setState('running')],
    ])
  }

  #stop(again: boolean) {
    this.setState('stopping')
    this.print(again ? 'Restarting server' : 'Stopping server', 'sys')
    this.#script([
      ...this.voice.stop.map((text): [number, () => void] => [int(150, 400), () => this.print(text)]),
      [500, () => this.#end('Server stopped')],
      ...(again ? [[700, () => this.start()] as [number, () => void]] : []),
    ])
    }

  #end(text: string) {
    if (text === 'Server killed') this.#job++
    this.print(text, 'sys')
    this.s.players = this.s.players.slice(0, 4)
    this.setState('offline')
  }

  install(startAfter: boolean, from = 0) {
    this.#run = Date.now()
    this.#seq = 0
    const log = installLog(this.s.detail.template_name)
    this.s.detail.install_error = undefined
    this.setState('installing')
    this.print([`Installing ${this.s.detail.template_name}`], 'sys', 'install')
    this.print(log.slice(0, from), 'out', 'install')
    this.#script([
      ...log.slice(from).map((text): [number, () => void] => [int(700, 1900), () => this.print(text, 'out', 'install')]),
      [800, () => {
        this.print('Installation finished', 'sys', 'install')
        this.setState('offline')
        addActivity(record('server.install_done', 'system', 0, this.s))
        if (startAfter) this.start()
      }],
    ])
  }

  command(text: string, actor: string) {
    this.print(text, 'in')
    addActivity(record('server.command', actor, 0, this.s, { command: text }))
    if (/^(stop|quit|\/stop)$/.test(text)) return this.#stop(false)
    setTimeout(() => this.print(this.voice.reply(text, this.s.players, this.s.max)), int(30, 160))
  }

  backup(name: string, by: string, location = 'node'): Backup {
    const backup: Backup = { id: newId(), name, state: 'running', size_bytes: 0, location, locked: false, created_by: by, created_at: nowIso() }
    this.backups = [backup, ...this.backups]
    setTimeout(() => {
      Object.assign(backup, { state: 'ready', size_bytes: Math.round(this.s.disk * 1024 * 1024 * 0.46), sha256: newId().padEnd(64, '0'), completed_at: nowIso() })
      this.tellBackup(backup)
      addActivity(record('backup.done', 'system', 0, this.s, { backup_id: backup.id, name, size_bytes: backup.size_bytes }))
    }, 6000)
    return backup
  }

  /** Reports the result when the run ends, like the panel does. */
  runSchedule(schedule: Schedule) {
    this.busySchedules.add(schedule.id)
    const delay = Math.min(6000, schedule.steps.reduce((ms, step) => ms + step.delay_seconds * 100, 800))
    setTimeout(() => {
      this.busySchedules.delete(schedule.id)
      schedule.last_run_at = nowIso()
      schedule.last_result = schedule.only_online && this.s.detail.state !== 'running' ? 'skipped' : 'ok'
      if (schedule.last_result === 'ok') {
        for (const step of schedule.steps) {
          if (step.action === 'backup') this.backup(schedule.name, `schedule: ${schedule.name}`)
          else if (step.action === 'command') this.command(step.payload, `schedule: ${schedule.name}`)
          else this.power(step.payload as PowerAction)
        }
      }
      addActivity(record('schedule.run', `schedule: ${schedule.name}`, 0, this.s, { schedule_id: schedule.id, name: schedule.name, result: schedule.last_result }))
    }, delay)
  }
}

export function broadcast(frame: Frame) {
  for (const wire of eventWires) wire.deliver(frame)
}

export function addActivity(entry: Activity) {
  entry.at = nowIso()
  activity.unshift(entry)
}

export const runners = new Map<string, Runner>()
export function addRunner(s: MockServer): Runner {
  const runner = new Runner(s)
  runners.set(s.detail.id, runner)
  return runner
}

/** What /api/events says first: the present, plus recent samples so charts have a past. */
export function present(visible: (r: Runner) => boolean, admin: boolean): Frame[] {
  const frames = [...runners.values()].filter(visible).flatMap((r): Frame[] => [
    { type: 'state', server_id: r.id, state: r.s.detail.state, busy: r.s.detail.busy },
    ...r.history.map((stats): Frame => ({ type: 'stats', server_id: r.id, stats })),
  ])
  if (admin) frames.push(...nodes.map((n): Frame => ({ type: 'node', node_id: n.id, online: n.online, node_stats: n.stats })))
  return frames
}

export function startEngine(crowd: boolean) {
  if (crowd) addCrowd()
  for (const s of servers) addRunner(s)
  setInterval(() => {
    if (net.down) return
    for (const runner of runners.values()) runner.tick()
    for (const node of nodes) {
      if (!node.stats) continue
      node.stats = { ...node.stats, cpu_percent: Math.round(Math.max(4, Math.min(96, node.stats.cpu_percent + between(-4, 4)))), at: nowIso(), uptime_seconds: node.stats.uptime_seconds + 2 }
      broadcast({ type: 'node', node_id: node.id, online: true, node_stats: node.stats })
    }
  }, TICK)
}

/** Someone pastes the join command on another machine a few seconds later. */
export function joinSoon(node: Node) {
  setTimeout(() => {
    node.online = true
    node.last_seen_at = nowIso()
    node.info ??= {
      version: 'v2.0.0', hostname: node.name, os: 'Debian 13', kernel: '6.12.57', arch: 'amd64', cpu_model: 'AMD EPYC 4464P', cpu_cores: 24,
      memory_mb: 65536, disk_mb: 953674, driver: 'systemd-system', isolation: 'strong', warnings: [],
    }
    node.stats ??= { cpu_percent: 5, memory_used_mb: 1430, disk_used_mb: 21000, load1: 0.2, uptime_seconds: 412, at: nowIso() }
    broadcast({ type: 'node', node_id: node.id, online: true, node_stats: node.stats })
    addActivity(record('node.online', 'system', 0, undefined, { node_id: node.id, name: node.name }))
    for (const r of runners.values()) if (r.s.detail.node_id === node.id) r.setState('running')
  }, 7000)
}

/** Sums that the panel computes on read. */
export function refresh() {
  const sum = (list: MockServer[]) => ({
    servers: list.length,
    memory_mb: list.reduce((n, s) => n + s.detail.limits.memory_mb, 0),
    cpu_percent: list.reduce((n, s) => n + s.detail.limits.cpu_percent, 0),
    disk_mb: list.reduce((n, s) => n + s.detail.limits.disk_mb, 0),
    databases: list.reduce((n, s) => n + (runners.get(s.detail.id)?.databases.length ?? 0), 0),
  })
  const all = [...runners.values()].map((r) => r.s)
  for (const user of users) user.usage = sum(all.filter((s) => s.detail.owner_id === user.id))
  for (const node of nodes) {
    const here = all.filter((s) => s.detail.node_id === node.id)
    node.reserved = sum(here)
    node.server_count = here.length
  }
}
