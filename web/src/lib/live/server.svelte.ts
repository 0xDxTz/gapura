import { getContext, setContext } from 'svelte'
import { api, ApiError, type Backup, type Frame, type ServerDetail, type State } from '$lib/api'
import { transport } from '$lib/api/transport'
import { i18n, t } from '$lib/i18n'
import { toasts } from '$lib/toasts.svelte'
import { ConsoleBuffer } from '$lib/console/buffer'
import { Connection } from './connection.svelte'
import { events } from './events.svelte'
import { servers, type LiveServer } from './servers.svelte'

/**
 * The server whose page is open. Tabs read it with useServer(). It keeps one
 * WebSocket for console, state, stats and backups while any tab is shown.
 */
export class OpenServer {
  /** Null until loaded; `live` may already be there when we came from the list. */
  detail = $state.raw<ServerDetail | null>(null)
  live = $state.raw<LiveServer | null>(null)
  error = $state.raw<ApiError | null>(null)
  /** The backup being put back, as far as we know. Set it when asking for a restore. */
  restoring = $state<string | null>(null)
  readonly console = new ConsoleBuffer()
  /** The dialog with the text for an issue. */
  reporting = $state(false)
  /** The console has told what it had: when it is empty now, there is nothing. */
  heard = $state(false)
  #addons = new Set<() => void>()
  #backups = new Set<(backup: Backup, gone: boolean) => void>()
  #connection = $state.raw<Connection | null>(null)
  #release: (() => void)[] = []
  /** What `detail` was read for. Not live.state: /api/events may have changed that first. */
  #state: State | null = null

  constructor(readonly id: string) {
    this.live = servers.get(id) ?? null
  }

  /**
   * The game runs but its port is closed, or it does not answer there, so most likely nobody can join. The second is only for Minecraft, which answers
   * unless somebody turned that off; others say nothing when they are not in a public list.
   */
  get silent(): boolean {
    return !!this.live?.closedPort || (/^(minecraft|bedrock)$/.test(this.detail?.template.query?.type ?? '') && !!this.live?.quiet)
  }

  /** Of the console socket. Without console.read there is none and state comes from /api/events. */
  get status() {
    return this.#connection?.status ?? events.status
  }

  open(): () => void {
    void this.reload()
    this.#release = [
      events.onResync(() => void this.reload()),
      events.on((frame) => {
        if (frame.server_id !== this.id) return
        if (frame.type === 'server_created') void this.reload() // our access changed
        else if (frame.state) this.#moved(frame.state)
      }),
    ]
    return () => {
      this.#release.forEach((stop) => stop())
      this.#connection?.stop()
    }
  }

  async reload() {
    try {
      this.set(await api.servers.get(this.id))
      this.error = null
      if (!this.live!.can('console.read')) {
        this.#connection?.stop()
        this.#connection = null
      } else if (!this.#connection) {
        this.#connection = new Connection(() => transport.socket(socketUrl(`/api/servers/${this.id}/ws`)), {
          message: (data) => this.#receive(JSON.parse(data) as Frame),
        })
        this.#connection.start()
      }
    } catch (e) {
      if (e instanceof ApiError) this.error = e
    }
  }

  /** Call with the response of any request that returns ServerDetail. */
  set(detail: ServerDetail) {
    this.detail = detail
    this.#state = detail.state
    this.live = servers.track(detail)
  }

  /** A backup was made, changed, or is `gone`. */
  onBackup(listener: (backup: Backup, gone: boolean) => void): () => void {
    this.#backups.add(listener)
    return () => this.#backups.delete(listener)
  }

  /** Plugins or mods were changed, here or by someone else. */
  onAddons(listener: () => void): () => void {
    this.#addons.add(listener)
    return () => this.#addons.delete(listener)
  }

  async command(command: string) {
    const socket = this.#connection?.socket as WebSocket | null | undefined
    if (socket) socket.send(JSON.stringify({ type: 'command', command } satisfies Frame))
    else await api.servers.command(this.id, command)
  }

  #receive(frame: Frame) {
    if (frame.lines) this.console.push(frame.lines)
    this.live?.apply(frame)
    if (frame.type === 'error' && frame.message) toasts.error(i18n.server(frame.message))
    if (frame.type === 'backup' || frame.type === 'backup_deleted')
      for (const listener of this.#backups) listener(frame.backup!, frame.type === 'backup_deleted')
    if (frame.type === 'restore') this.#restored(frame)
    if (frame.type === 'addons') for (const listener of this.#addons) listener()
    if (frame.type === 'transfer') this.#moving(frame)
    // A new connection: the end of a restore may have been told while there was none.
    if (frame.type === 'hello') {
      this.heard = true
      if (frame.busy !== 'restore') this.restoring = null
    }
    if (frame.state) this.#moved(frame.state)
  }

  /** Install errors, restart_needed and restart_at live in the detail and change with the state. */
  #moved(state: State) {
    // A crashed server may give up without any other state in between.
    if (state === this.#state && state !== 'crashed') return
    this.#state = state
    void this.reload()
  }

  /** Progress of a move to another node. Without `transfer` it is over, and the server has a new address. */
  #moving({ transfer }: Frame) {
    const before = this.detail?.transfer
    const cancelled = transfer?.state === 'cancelled'
    if (this.detail) this.detail = { ...this.detail, transfer: cancelled ? undefined : transfer }
    if (cancelled) toasts.ok(t('transfer.cancelled', { node: transfer.to_node_name }))
    if (transfer && !cancelled) return
    void this.reload().then(() => {
      if (before && !cancelled && before.state !== 'failed' && this.detail?.node_id === before.to_node_id) {
        toasts.ok(t('transfer.done', { name: this.detail.name, node: before.to_node_name }))
      }
    })
  }

  #restored({ backup, message }: Frame) {
    this.restoring = null
    if (message) toasts.error(t('backups.restore.bad', { error: i18n.server(message) }))
    // Without a name the backup was deleted while it was being restored.
    else toasts.ok(backup?.name ? t('backups.restore.done', { name: backup.name }) : t('activity.backup.restored'))
  }
}

function socketUrl(path: string): string {
  return `${location.protocol === 'https:' ? 'wss' : 'ws'}://${location.host}${path}`
}

const KEY = Symbol('server')
export const provideServer = (current: () => OpenServer) => setContext(KEY, current)
/** The open server, for the tabs of a server page. Call it during component setup. */
export const useServer = (): OpenServer => getContext<() => OpenServer>(KEY)()
