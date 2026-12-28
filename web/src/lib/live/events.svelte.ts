import type { Frame } from '$lib/api'
import { transport } from '$lib/api/transport'
import { Connection } from './connection.svelte'

type Listener = (frame: Frame) => void

/** GET /api/events: state and stats of every server the user can see. */
class Events {
  #listeners = new Set<Listener>()
  #resync = new Set<() => void>()
  #connection = new Connection(() => transport.events('/api/events'), {
    message: (data) => {
      const frame = JSON.parse(data) as Frame
      for (const listener of this.#listeners) listener(frame)
    },
    open: (again) => {
      if (again) for (const reload of this.#resync) reload()
    },
    lost: () => this.whenLost(),
  })

  /** Set by the session: the panel also hangs up on people who may no longer listen. */
  whenLost = () => {}

  get status() {
    return this.#connection.status
  }

  start() {
    this.#connection.start()
  }
  stop() {
    this.#connection.stop()
  }

  /** `$effect(() => events.on(frame => …))`: the returned function unsubscribes. */
  on(listener: Listener): () => void {
    this.#listeners.add(listener)
    return () => this.#listeners.delete(listener)
  }

  /** Runs after a reconnect, when events may have been missed: reload what you show. */
  onResync(reload: () => void): () => void {
    this.#resync.add(reload)
    return () => this.#resync.delete(reload)
  }
}

export const events = new Events()
