import type { ConsoleLine } from '$lib/api'

export const MAX_LINES = 5000

export interface Change {
  added: ConsoleLine[]
  /** How many of the oldest lines fell off. */
  dropped: number
  /** Lines the panel no longer had when we came back; shown as a gap before `added`. */
  missed: number
}

/**
 * The recent console of one server. After a reconnect the panel sends its recent
 * lines again; (run, seq) tells which of them we already have.
 */
export class ConsoleBuffer {
  lines: ConsoleLine[] = []
  #last = new Map<number, number>() // run -> highest seq seen
  #listeners = new Set<(change: Change) => void>()

  constructor(private readonly max = MAX_LINES) {}

  push(incoming: ConsoleLine[]): void {
    const added: ConsoleLine[] = []
    let missed = 0
    for (const line of incoming) {
      const last = this.#last.get(line.run)
      if (last !== undefined) {
        if (line.seq <= last) continue
        if (added.length === 0) missed = line.seq - last - 1
      }
      this.#last.set(line.run, line.seq)
      added.push(line)
    }
    if (!added.length) return
    const all = this.lines.concat(added)
    const dropped = Math.max(0, all.length - this.max)
    this.lines = dropped ? all.slice(dropped) : all
    for (const listener of this.#listeners) listener({ added, dropped, missed })
  }

  on(listener: (change: Change) => void): () => void {
    this.#listeners.add(listener)
    return () => this.#listeners.delete(listener)
  }
}
