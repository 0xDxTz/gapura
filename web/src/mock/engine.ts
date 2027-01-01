/**
 * Runs the mock servers: states change, consoles talk, stats drift, and every
 * open "connection" hears about it the way a real panel would tell it.
 */
import type { Activity, Addon, Backup, ConsoleLine, Database, Frame, Member, Node, PowerAction, Schedule, ServerStats, State } from '$lib/api'
import { plain } from '$lib/console/sgr'
import { addCrowd, at, IDLE, nodes, servers, users, VERSION, type MockServer } from './data'
import { jarsOf, makeAddons, makeDatabases } from './extras'
import { makeFiles, type MockFile } from './files'
import { inked, installLog, voiceOf, type Beat, type Cast } from './games'
import { activity, makeBackups, makeMembers, makeSchedules, record, rememberPeople, tell } from './past'
import { between, hash, int, newId, nowIso, pick, random } from './random'
import { rights } from './routes'
import { sharePages } from './share'

const TICK = 2000
const SAMPLES = 60 // as many as the charts show
const KEEP = 600
/** How many things have happened on a console before the visitor came. */
const PAST = 110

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
  schedules: Schedule[]
  members: Member[]
  databases: Database[]
  addons: Addon[]
  /** When what the game loads last changed. */
  addonsAt = 0
  history: ServerStats[] = []
  busySchedules = new Set<string>()
  /** The files as a backup found them; older ones have those of the beginning. */
  #packed = new Map<string, Map<string, MockFile>>()
  /** Its state before its node went away. */
  was?: State
  #run: number
  #seq = 0
  #job = 0
  #cpu: number
  /** When the game says something next. */
  #next = 0
  #memo: Cast['memo'] = {}
  #times: Record<string, number> = {}
  /** Since when somebody plays. */
  #joined = new Map<string, number>()
  /** What was loaded at the last start, whatever is installed now. */
  #loaded: Cast['addons'] = []

  constructor(readonly s: MockServer, fresh = false) {
    const { detail } = s
    this.#run = Math.max(1, s.since)
    this.members = fresh ? [] : makeMembers(detail.id)
    this.addons = makeAddons(detail)
    this.files = makeFiles(detail, s.crowd, jarsOf(detail, this.addons))
    this.#packed.set('', new Map(this.files))
    this.schedules = fresh ? [] : makeSchedules(s)
    this.backups = fresh ? [] : makeBackups(s, this.schedules)
    if (!fresh) tell(s, this.schedules, this.backups)
    this.databases = makeDatabases(detail)
    this.#cpu = s.cpu
    this.#load()
    this.#past()
  }

  get id() {
    return this.s.detail.id
  }
  get voice() {
    return voiceOf(this.s.detail.template_id)
  }
  /** The console as a file. */
  get log() {
    return this.lines.filter((l) => l.stream === 'out' || l.stream === 'err').map((l) => `${plain(l.text)}\n`).join('')
  }

  #cast(now = Date.now()): Cast {
    const { s } = this
    return {
      detail: s.detail, players: s.players, max: s.max, files: this.files, addons: this.#loaded, memo: this.#memo,
      every: (minutes, what) => {
        const last = (this.#times[what] ??= now - between(0, minutes) * 60_000)
        if (now - last < minutes * 60_000) return false
        this.#times[what] = now
        return true
      },
      played: (name) => (now - (this.#joined.get(name) ?? now)) / 60_000,
      leave: (name) => void (s.players = s.players.filter((p) => p !== name)),
    }
  }
  #load() {
    this.#loaded = this.addons.filter((a) => a.enabled && !a.missing).map(({ name, version }) => ({ name, version }))
  }

  /** Fills console and stats with a believable past. */
  #past() {
    const { state } = this.s.detail
    const old = (texts: string[], minutes: number, each: number, stream = 'out') =>
      this.lines.push(...texts.map((text, i) => this.#line(stream, text, new Date(Date.now() - minutes * 60_000 + i * each * 1000))))
    if (state === 'installing') return this.install(false, 4)
    if (state === 'install_failed') {
      old([`Installing ${this.s.detail.template_name}.`], 11, 0, 'sys')
      old(installLog(this.s.detail).lines, 10.8, 5.6)
      old(['Installation failed (exit code 8).'], 8, 0, 'sys')
    } else if (state === 'running') this.#replay()
    else if (state === 'crashed') {
      const from = 16
      old([`Starting ${this.s.detail.template_name}.`], from, 0, 'sys')
      old(this.voice.boot(this.#cast()), from - 0.1, 2)
      old(this.voice.crash ?? [], 12.2, 0.1, 'err')
      old(['The server ended by itself (signal 6).', 'It crashed 5 times in a row and will not be restarted again. Fix the cause, then start it.'], 12, 0, 'sys')
    } else if (state === 'sleeping') {
      // Somebody came, played for two hours and left; fifteen minutes later it fell asleep.
      const [guest = ''] = this.s.crowd
      const cast = this.#cast()
      const lines = (beats: Beat[]) => beats.map(([, text]) => text)
      old([`Starting ${this.s.detail.template_name}.`], 205, 0, 'sys')
      old(this.voice.boot(cast), 204.9, 0.5)
      old(lines(this.voice.join(cast, guest)), 203.8, 0.3)
      old(lines(this.voice.leave(cast, guest)), 89.2, 0)
      old(this.voice.stop(cast), 74.2, 0.4)
      old(['Stopped.'], 74, 0, 'sys')
    } else if (state === 'offline' && this.s.detail.suspended) {
      old(this.voice.stop(this.#cast()), 28 * 1440 + 0.2, 0.5)
      old(['Stopped.'], 28 * 1440, 0, 'sys')
    }
    if (state === 'running') for (let i = SAMPLES; i > 0; i--) this.history.push(this.#sample(new Date(Date.now() - i * TICK)))
    else if (state !== 'unknown') this.history.push({ ...this.#sample(new Date()), cpu_percent: 0, memory_mb: 0, processes: 0, uptime_seconds: 0, players: undefined })
    this.s.detail.stats = this.history.at(-1)
  }

  /** Lets the last hours pass in one go, by the same rules as the live console. */
  #replay() {
    const { s } = this
    const now = Date.now()
    let clock = 0
    const beats: [at: number, text: string][] = []
    for (const p of s.players) this.#joined.set(p, 0)
    for (let i = 0; i < PAST; i++) {
      let t = clock
      const [scene, gap] = this.#scene(clock)
      for (const [after, text] of scene) beats.push([(t += after * 1000), text])
      clock = t + gap * 1000
    }
    // It ends now, and not before the server started.
    const from = now - clock
    this.#next = now + int(2, 5) * 1000
    for (const what in this.#times) this.#times[what]! += from
    for (const [p, at] of this.#joined) this.#joined.set(p, at ? from + at : Math.max(s.since, from - (hash(p) % 95) * 60_000))
    for (const [at, text] of beats) if (from + at >= s.since) this.lines.push(this.#line('out', text, new Date(from + at)))
    this.lines = this.lines.slice(-KEEP)
  }

  /** The next thing to happen, and how long it is quiet afterwards, in seconds. */
  #scene(at: number): [Beat[], gap: number] {
    const { s, voice } = this
    const cast = this.#cast(at)
    const short = s.usual - s.players.length
    const away = s.crowd.filter((p) => !s.players.includes(p))
    const quiet = (voice.pace / Math.sqrt(s.players.length + 1)) * between(0.35, 1.8)
    if (away.length && (short > 2 || random() < 0.08)) {
      if (random() < 0.5 + short * 0.2 && (!s.max || s.players.length < s.max)) {
        const p = pick(away)
        s.players = [...s.players, p]
        this.#joined.set(p, at)
        return [voice.join(cast, p), short > 2 ? between(2, 9) : quiet]
      }
      if (s.players.length > 1) {
        const p = pick(s.players)
        s.players = s.players.filter((x) => x !== p)
        return [voice.leave(cast, p), quiet]
      }
    }
    return [voice.live(cast), quiet]
  }

  #line(stream: string, text: string, at = new Date()): ConsoleLine {
    return { seq: ++this.#seq, run: this.#run, stream, text: inked(text, at, this.s.since), at: at.toISOString() }
  }

  #sample(at: Date): ServerStats {
    const { s } = this
    const { limits, state, template } = s.detail
    this.#cpu += (s.cpu - this.#cpu) * 0.12 + between(-1, 1) * s.cpu * 0.14
    const warm = Math.min(1, (at.getTime() - s.since) / 45_000)
    return {
      cpu_percent: Math.round(Math.max(0.4, Math.min(this.#cpu * (state === 'starting' ? 1.6 : 1), limits.cpu_percent || 800)) * 10) / 10,
      memory_mb: Math.round(Math.min(s.memory * (0.35 + 0.65 * warm) * (1 + between(-0.008, 0.012)), limits.memory_mb)),
      disk_mb: s.disk,
      processes: 1 + (hash(s.detail.template_id) % 3),
      uptime_seconds: Math.max(0, Math.round((at.getTime() - s.since) / 1000)),
      players: state === 'running' && template.query ? { online: s.players.length, max: s.max, names: s.players.slice(0, 12) } : undefined,
      at: at.toISOString(),
    }
  }

  // ---- talking to the browser ----

  print(texts: string | string[], stream = 'out', type = 'line') {
    if (Array.isArray(texts) && !texts.length) return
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
    const stats = this.#sample(new Date())
    detail.stats = stats
    this.history = [...this.history, stats].slice(-SAMPLES)
    this.#tell({ type: 'stats', stats })
    broadcast({ type: 'stats', server_id: this.id, stats })
    if (detail.state !== 'running' || !this.voice.pace || Date.now() < this.#next) return
    const [beats, quiet] = this.#scene(Date.now())
    const run = this.#run
    let wait = 0
    for (const [after, text] of beats) {
      wait += after * 1000
      setTimeout(() => run === this.#run && detail.state === 'running' && this.print(text), wait)
    }
    this.#next = Date.now() + wait + quiet * 1000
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
    else if (action === 'kill') {
      this.#job++
      this.#end('Stopped.')
    }
    else this.#stop(action === 'restart')
  }

  start() {
    const { s } = this
    this.#run = Date.now()
    this.#seq = 0
    this.#memo = {}
    this.#times = {}
    this.#load()
    this.#configure()
    s.since = Date.now()
    s.players = []
    this.history = []
    this.setState('starting')
    this.print(`Starting ${s.detail.template_name}.`, 'sys')
    const boot = this.voice.boot(this.#cast())
    this.#script([
      ...boot.map((text, i): [number, () => void] => [i ? int(60, 420) : 400, () => this.print(text)]),
      [300, () => {
        // Whoever was thrown out comes back, one after another.
        this.#next = Date.now() + 5000
        this.setState('running')
      }],
    ])
  }

  /** Writes the settings into the game's own files, as the panel does before every start. */
  #configure() {
    const { detail } = this.s
    const { variables, limits, ports } = detail
    this.s.max = Number(variables.MAX_PLAYERS ?? variables.MAX_USERS ?? this.s.max)
    const values: Record<string, string> = { ...variables, SERVER_NAME: detail.name, MEMORY_MB: String(limits.memory_mb), PORT: String(ports[0]!.port), BIND_IP: '' }
    for (const { path, format, set, keep } of detail.template.files) {
      const file = this.files.get(`/${path}`)
      if (file?.content === undefined || !/properties|ini/.test(format)) continue
      const lines = file.content.replace(/\n$/, '').split('\n')
      for (const [key, value] of Object.entries(set)) {
        const at = lines.findIndex((l) => l.startsWith(`${key}=`))
        if (at >= 0 && (keep as string[] | undefined)?.includes(key)) continue
        const line = `${key}=${value.replace(/\{\{(\w+)\}\}/g, (_, name: string) => values[name] ?? '')}`
        if (at < 0) lines.push(line)
        else lines[at] = line
      }
      const content = `${lines.join('\n')}\n`
      if (content !== file.content) this.files.set(`/${path}`, { ...file, content, size: content.length, modified: nowIso() })
    }
  }

  #stop(again: boolean, asked = true) {
    this.setState('stopping')
    this.#script([
      ...this.voice.stop(this.#cast()).map((text): [number, () => void] => [int(60, 260), () => this.print(text)]),
      [400, () => this.#end(asked ? 'Stopped.' : 'The game stopped itself.')],
      ...(again ? [[700, () => this.start()] as [number, () => void]] : []),
    ])
  }

  #end(text: string) {
    this.print(text, 'sys')
    this.s.players = []
    this.setState('offline')
  }

  install(startAfter: boolean, from = 0) {
    const { detail } = this.s
    const { lines, failed } = installLog(detail)
    const steam = lines.length > 12
    this.#run = Date.now()
    this.#seq = 0
    detail.install_error = undefined
    this.setState('installing')
    this.print(`Installing ${detail.template_name}.`, 'sys')
    this.print(lines.slice(0, from))
    this.#script([
      ...lines.slice(from).map((text): [number, () => void] => [steam ? int(700, 1900) : int(500, 1100), () => this.print(text)]),
      [800, () => {
        if (failed) {
          detail.install_error = `The install script failed (exit code 8): ${failed}`
          this.print('Installation failed (exit code 8).', 'sys')
          this.setState('install_failed')
          return addActivity(record('server.install_failed', 'system', 0, this.s, { error: detail.install_error }))
        }
        this.print('Installation finished.', 'sys')
        this.setState('offline')
        addActivity(record('server.install_done', 'system', 0, this.s))
        if (startAfter) this.start()
      }],
    ])
  }

  command(text: string, actor: string) {
    this.print(text, 'in')
    addActivity(record('server.command', actor, 0, this.s, { command: text }))
    if (this.s.detail.state !== 'running') return // it reads them once it is ready
    if (/^\/?(stop|quit|exit|shutdown)$/.test(text.trim())) return this.#stop(false, false)
    if (/^\/?restart$/.test(text.trim())) return this.#stop(true)
    setTimeout(() => this.print(this.voice.reply(this.#cast(), text)), int(30, 160))
  }

  backup(name: string, by: string, location = 'node'): Backup {
    const backup: Backup = { id: newId(), name, state: 'running', size_bytes: 0, location, locked: false, created_by: by, created_at: nowIso() }
    this.backups = [backup, ...this.backups]
    this.#packed.set(backup.id, new Map(this.files))
    setTimeout(() => {
      Object.assign(backup, { state: 'ready', size_bytes: Math.round(this.s.disk * 1024 * 1024 * 0.43), sha256: Array.from({ length: 8 }, (_, i) => hash(backup.id + i).toString(16).padStart(8, '0')).join(''), completed_at: nowIso() })
      this.tellBackup(backup)
      addActivity(record('backup.done', 'system', 0, this.s, { backup_id: backup.id, name, size_bytes: backup.size_bytes }))
    }, 6000)
    return backup
  }

  /** Puts the files of a backup back; `wipe` takes away whatever came later. */
  unpack(backup: Backup, wipe: boolean) {
    const files = this.#packed.get(backup.id) ?? this.#packed.get('')!
    this.files = new Map(wipe ? files : [...this.files, ...files])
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
/** `fresh`: just made, so it has no past. */
export function addRunner(s: MockServer, fresh = false): Runner {
  const runner = new Runner(s, fresh)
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

/** A machine is as busy as what runs on it. */
function measure(node: Node): NonNullable<Node['stats']> {
  const [memory, disk, cpu] = IDLE[node.id] ?? [1430, 21_000, 1]
  const here = [...runners.values()].filter((r) => r.s.detail.node_id === node.id)
  const sum = (of: (r: Runner) => number) => here.reduce((n, r) => n + of(r), 0)
  const cores = node.info?.cpu_cores ?? 8
  const busy = sum((r) => r.s.detail.stats?.cpu_percent ?? 0) / cores
  return {
    cpu_percent: Math.round(Math.min(98, cpu + busy + between(-0.6, 0.6)) * 10) / 10,
    memory_used_mb: Math.round(memory + sum((r) => r.s.detail.stats?.memory_mb ?? 0)),
    disk_used_mb: Math.round(disk + sum((r) => r.s.disk + r.backups.reduce((n, b) => n + (b.location === 'node' ? b.size_bytes / 1048576 : 0), 0))),
    load1: Math.round(((busy + cpu) / 100) * cores * between(1.02, 1.12) * 100) / 100,
    uptime_seconds: (node.stats?.uptime_seconds ?? 0) + TICK / 1000,
    at: nowIso(),
  }
}

/** The last minutes of every machine. */
const seen = new Map<string, NonNullable<Node['stats']>[]>()
/** A page that has just asked for a node gets the chart it would have drawn by now. */
export function showPast(list: Node[]) {
  const tell = () => {
    if (!eventWires.size) return void setTimeout(tell, 100) // the page has only just been opened
    for (const { id, online } of list) if (online) for (const node_stats of seen.get(id) ?? []) broadcast({ type: 'node', node_id: id, online: true, node_stats })
  }
  setTimeout(tell, 60)
}

export function startEngine(crowd: boolean) {
  if (crowd) addCrowd()
  for (const s of servers) addRunner(s)
  rememberPeople(at)
  for (const node of nodes) if (node.stats) seen.set(node.id, Array.from({ length: SAMPLES }, (_, i) => ({ ...measure(node), at: new Date(Date.now() - (SAMPLES - i) * TICK).toISOString() })))
  const machines = () => {
    for (const node of nodes) {
      if (!node.stats || !node.online) continue
      node.stats = measure(node)
      seen.set(node.id, [...(seen.get(node.id) ?? []), node.stats].slice(-SAMPLES))
      node.last_seen_at = nowIso()
      broadcast({ type: 'node', node_id: node.id, online: true, node_stats: node.stats })
    }
  }
  machines()
  const watching = /\/status\//.test(location.pathname)
  setInterval(() => {
    if (net.down) return
    for (const runner of runners.values()) runner.tick()
    machines()
    if (!watching) sharePages(runners.values())
  }, TICK)
}

/** Takes a machine away or brings it back, with everything on it. */
export function setNode(node: Node, online: boolean) {
  node.online = online
  broadcast({ type: 'node', node_id: node.id, online })
  for (const r of runners.values()) {
    if (r.s.detail.node_id !== node.id) continue
    if (online) r.setState(r.was ?? 'offline')
    else {
      r.was = r.s.detail.state
      r.setState('unknown')
    }
  }
}

/** Someone pastes the join command on another machine a few seconds later. */
export function joinSoon(node: Node) {
  setTimeout(() => {
    node.last_seen_at = nowIso()
    node.info ??= {
      version: VERSION, system: 'linux', hostname: node.name, os: 'Debian 13', kernel: '6.12.57', arch: 'amd64', cpu_model: 'AMD EPYC 4464P', cpu_cores: 24,
      memory_mb: 65536, disk_mb: 953674, driver: 'systemd-system', isolation: 'strong', worlds: true, warnings: [],
    }
    node.stats ??= { cpu_percent: 5, memory_used_mb: 1430, disk_used_mb: 21000, load1: 0.2, uptime_seconds: 412, at: nowIso() }
    setNode(node, true)
    broadcast({ type: 'node', node_id: node.id, online: true, node_stats: node.stats })
    addActivity(record('node.online', 'system', 0, undefined, { node_id: node.id, name: node.name }))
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
