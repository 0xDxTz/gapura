import { untrack } from 'svelte'

export type Status = 'connecting' | 'open' | 'lost'

interface Socketish {
  close(): void
  onopen: ((e: any) => void) | null
  onerror: ((e: any) => void) | null
  onmessage: ((e: any) => void) | null
}

/** Long enough for a glance at another tab, short enough to free the connection and the phone's radio. */
const HIDDEN_GRACE = 60_000

/**
 * Keeps one EventSource or WebSocket alive: reconnects with growing pauses, at
 * once when the network or the tab comes back, and lets go while nobody looks.
 * Browsers allow six connections per host over HTTP/1.1, so forgotten tabs that
 * hold on to theirs would freeze the seventh.
 */
export class Connection {
  status = $state<Status>('connecting')
  #open: () => Socketish
  #socket: Socketish | null = null
  #timer: ReturnType<typeof setTimeout> | undefined
  #hideTimer: ReturnType<typeof setTimeout> | undefined
  #tries = 0
  #running = false
  #opened = false

  constructor(
    open: () => Socketish,
    private readonly handlers: {
      message: (data: string) => void
      /** Runs on every successful connect; `again` is true when something may have been missed. */
      open?: (again: boolean) => void
      /** Runs whenever it breaks or cannot be made. The browser does not tell why. */
      lost?: () => void
    },
  ) {
    this.#open = open
  }

  start() {
    if (this.#running) return
    this.#running = true
    this.status = 'connecting'
    addEventListener('online', this.#wake)
    document.addEventListener('visibilitychange', this.#visibility)
    this.#connect()
  }

  stop() {
    this.#running = false
    removeEventListener('online', this.#wake)
    document.removeEventListener('visibilitychange', this.#visibility)
    clearTimeout(this.#timer)
    clearTimeout(this.#hideTimer)
    this.#drop()
  }

  #connect() {
    clearTimeout(this.#timer)
    this.#drop()
    const socket = (this.#socket = this.#open())
    socket.onopen = () => {
      this.#tries = 0
      this.status = 'open'
      this.handlers.open?.(this.#opened)
      this.#opened = true
    }
    socket.onmessage = (e: MessageEvent<string>) => this.handlers.message(e.data)
    socket.onerror = () => this.#lost(socket)
    if (socket instanceof WebSocket || 'onclose' in socket) (socket as WebSocket).onclose = () => this.#lost(socket)
  }

  #lost(socket: Socketish) {
    if (socket !== this.#socket || !this.#running) return
    this.#drop()
    this.status = 'lost'
    this.handlers.lost?.()
    const pause = Math.min(15_000, 500 * 2 ** this.#tries++)
    this.#timer = setTimeout(() => this.#connect(), pause * (0.75 + Math.random() / 2))
  }

  #drop() {
    const socket = this.#socket
    this.#socket = null
    if (!socket) return
    socket.onopen = socket.onerror = socket.onmessage = null
    if ('onclose' in socket) (socket as WebSocket).onclose = null
    socket.close()
  }

  #wake = () => {
    if (!this.#running || this.#socket) return
    this.#tries = 0
    this.#connect()
  }

  #visibility = () => {
    clearTimeout(this.#hideTimer)
    if (document.hidden) {
      this.#hideTimer = setTimeout(() => {
        clearTimeout(this.#timer)
        this.#drop()
      }, HIDDEN_GRACE)
    } else {
      this.#wake()
    }
  }

  /** The raw socket, for sending. Null while disconnected. */
  get socket(): Socketish | null {
    return untrack(() => (this.status === 'open' ? this.#socket : null))
  }
}
