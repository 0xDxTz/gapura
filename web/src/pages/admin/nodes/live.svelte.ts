import { api, ApiError, type Frame, type Node } from '$lib/api'
import { events } from '$lib/live/events.svelte'
import { HISTORY } from '$lib/live/servers.svelte'

/** A node as the screen sees it: the record, plus what events change about it. */
export class LiveNode {
  info = $state.raw({} as Node)
  /** The last sixty samples of the processor, oldest first. */
  cpu = $state.raw<number[]>([])
  #last = ''

  constructor(info: Node) {
    this.update(info)
  }

  readonly stats = $derived(this.info.online ? this.info.stats : undefined)
  /** Made, but its machine has never called. */
  readonly awaited = $derived(!this.info.online && !this.info.info)

  update(info: Node) {
    this.info = info
    if (!info.online) this.cpu = []
    else if (info.stats && info.stats.at !== this.#last) {
      this.#last = info.stats.at
      this.cpu = [...this.cpu, info.stats.cpu_percent].slice(-HISTORY)
    }
  }
}

/** Every node, for the admin pages. Follows events for as long as a page watches. */
class Nodes {
  list = $state.raw<LiveNode[] | null>(null)
  error = $state.raw<ApiError | null>(null)
  #timer: ReturnType<typeof setTimeout> | undefined

  async load() {
    try {
      const infos = await api.nodes.list()
      this.list = infos
        .map((info) => {
          const known = this.get(info.id)
          known?.update(info)
          return known ?? new LiveNode(info)
        })
        .sort((a, b) => Number(b.info.local) - Number(a.info.local) || a.info.name.localeCompare(b.info.name))
      this.error = null
    } catch (e) {
      if (!(e instanceof ApiError)) throw e
      this.error = e
    }
  }

  get(id: string) {
    return this.list?.find((n) => n.info.id === id)
  }

  /** `$effect(() => nodes.watch())` */
  watch(): () => void {
    void this.load()
    const off = [events.on((frame) => this.#apply(frame)), events.onResync(() => void this.load())]
    return () => {
      clearTimeout(this.#timer)
      this.#timer = undefined
      for (const stop of off) stop()
    }
  }

  #apply(frame: Frame) {
    const changed = frame.type === 'server_created' || frame.type === 'server_deleted'
    if (frame.type !== 'node' && !changed) return
    const node = this.get(frame.node_id ?? '')
    // What a machine is, and what its servers reserve, only the full record tells.
    if (!node || (frame.online !== undefined && frame.online !== node.info.online)) {
      this.#timer ??= setTimeout(() => {
        this.#timer = undefined
        void this.load()
      }, 300)
    }
    node?.update({
      ...node.info,
      online: frame.online ?? node.info.online,
      stats: frame.node_stats ?? node.info.stats,
      network: frame.node_network ?? node.info.network,
      last_seen_at: frame.online ? new Date().toISOString() : node.info.last_seen_at,
    })
  }
}

export const nodes = new Nodes()
