import { api, ApiError, type Frame, type Perm, type Phase, type PowerAction, type Server, type ServerStats, type State } from '$lib/api'
import { t } from '$lib/i18n'
import { toasts } from '$lib/toasts.svelte'
import { events } from './events.svelte'

export const HISTORY = 60
/** Samples without an answer, one every two seconds. The game is asked every 15. */
const QUIET = 18

const BUSY: Record<string, Phase> = { restore: 'restoring', transfer: 'moving' }

/** One server as the screen sees it: the record, plus what events change about it. */
export class LiveServer {
  info = $state.raw({} as Server)
  state = $state<State>('unknown')
  /** What keeps a stopped server from starting: "restore", "transfer" or nothing. */
  busy = $state('')
  /** The port players need and nothing listens on, although the game runs; otherwise 0. */
  closedPort = $state(0)
  stats = $state.raw<ServerStats>()
  /** The last sixty samples, oldest first. */
  #samples = $state.raw<ServerStats[]>([])
  readonly cpu = $derived(this.#samples.map((s) => s.cpu_percent))
  readonly memory = $derived(this.#samples.map((s) => s.memory_mb))
  /** When this page saw the server begin to run; 0 if it ran before. */
  #since = 0
  /**
   * It has run for a while, and the game has not said once who plays. Means nothing for a game that nobody asks;
   * see OpenServer.silent.
   */
  readonly quiet = $derived.by(() => {
    const last = this.#samples.slice(-QUIET)
    const now = last.at(-1)
    if (this.state !== 'running' || last.length < QUIET || !now || now.uptime_seconds < 60) return false
    return Date.parse(now.at) - this.#since > 30_000 && !last.some((s) => s.players)
  })
  /** A power action was asked for and its effect has not arrived yet. */
  asked = $state<PowerAction | null>(null)

  readonly phase: Phase = $derived(this.info.suspended ? 'suspended' : BUSY[this.busy] ?? (this.state === 'running' && this.closedPort ? 'closed' : this.state))
  /** Stats linger after a stop; only show them while a process exists. */
  readonly up = $derived(this.state === 'running' || this.state === 'starting' || this.state === 'stopping')

  constructor(info: Server) {
    this.update(info)
  }

  get id() {
    return this.info.id
  }

  update(info: Server) {
    this.info = info
    this.setState(info.state)
    this.busy = info.busy
    this.closedPort = info.closed_port ?? 0
    if (info.stats) this.setStats(info.stats)
  }

  setState(state: State) {
    if (state !== this.state) {
      this.asked = null
      if (state === 'running') this.#since = this.state === 'unknown' ? 0 : Date.now()
    }
    this.state = state
    if (this.up) return
    this.#samples = []
    // Only what is on disk outlives the process; the next start must not begin with old numbers.
    if (this.stats) this.stats = { ...this.stats, cpu_percent: 0, memory_mb: 0, uptime_seconds: 0, players: undefined }
  }

  setStats(stats: ServerStats) {
    // The same sample arrives on both live channels, and past ones may be replayed on connect.
    if (!this.stats || stats.at > this.stats.at) this.stats = stats
    if (!this.up || this.#samples.some((s) => s.at === stats.at)) return
    const next = [...this.#samples, stats]
    if (next.length > 1 && next.at(-2)!.at > stats.at) next.sort((a, b) => (a.at < b.at ? -1 : 1))
    this.#samples = next.slice(-HISTORY)
  }

  apply(frame: Frame) {
    if (frame.state) {
      this.setState(frame.state)
      this.busy = frame.busy ?? ''
      this.closedPort = frame.closed_port ?? 0
    }
    if (frame.stats) this.setStats(frame.stats)
    if (frame.type === 'network' && frame.address && frame.address !== this.info.address) this.info = { ...this.info, address: frame.address }
  }

  can(perm: Perm): boolean {
    return this.info.permissions.includes(perm)
  }

  /** Asks for a power change. Success shows as the state changing, failure as a toast. */
  async power(action: PowerAction) {
    this.asked = action
    try {
      await api.servers.power(this.id, action)
      // The state normally follows within a moment; never leave a button spinning if it does not.
      setTimeout(() => {
        if (this.asked === action) this.asked = null
      }, 8000)
    } catch (e) {
      this.asked = null
      toasts.error(e instanceof ApiError ? e.message : t('error.internal'))
    }
  }
}

class Servers {
  /** Null until the first load. Sorted by name. */
  list = $state.raw<LiveServer[] | null>(null)
  error = $state.raw<ApiError | null>(null)
  /** Admin only: everyone's servers instead of one's own. */
  all = $state(false)
  #byId = new Map<string, LiveServer>()
  #turn = 0

  constructor() {
    events.on((frame) => this.#apply(frame))
    events.onResync(() => void this.load())
  }

  async load(all = this.all) {
    const turn = ++this.#turn
    this.all = all
    try {
      const infos = await api.servers.list(all)
      if (turn !== this.#turn) return
      this.list = infos.map((info) => this.track(info)).sort((a, b) => a.info.name.localeCompare(b.info.name))
      this.error = null
    } catch (e) {
      if (turn === this.#turn && e instanceof ApiError) this.error = e
    }
  }

  get(id: string): LiveServer | undefined {
    return this.#byId.get(id)
  }

  /** Registers or refreshes a server we learned about elsewhere, e.g. from its own page. */
  track(info: Server): LiveServer {
    const known = this.#byId.get(info.id)
    if (known) {
      known.update(info)
      return known
    }
    const server = new LiveServer(info)
    this.#byId.set(info.id, server)
    return server
  }

  forget(id: string) {
    this.#byId.delete(id)
    this.list = this.list?.filter((s) => s.id !== id) ?? null
  }

  clear() {
    this.#turn++
    this.#byId.clear()
    this.list = null
    this.error = null
    this.all = false
  }

  #apply(frame: Frame) {
    if (!frame.server_id) return
    if (frame.type === 'server_deleted') this.forget(frame.server_id)
    else if (frame.type === 'server_created') void this.load()
    else this.#byId.get(frame.server_id)?.apply(frame)
  }
}

export const servers = new Servers()
