import { load, save } from '$lib/storage'

const KEEP = 100

/** Commands sent to one server, recalled with the arrow keys like in a shell. */
export class CommandHistory {
  #entries: string[]
  #cursor: number
  #draft = ''

  constructor(private readonly server: string) {
    this.#entries = load<string[]>(`history.${server}`, [])
    this.#cursor = this.#entries.length
  }

  add(command: string) {
    this.#entries = [...this.#entries.filter((c) => c !== command), command].slice(-KEEP)
    this.#cursor = this.#entries.length
    this.#draft = ''
    save(`history.${this.server}`, this.#entries)
  }

  /** The previous command that starts with what was typed, or null at the end of the line. */
  older(typed: string): string | null {
    if (this.#cursor === this.#entries.length) this.#draft = typed
    for (let i = this.#cursor - 1; i >= 0; i--) {
      if (this.#entries[i]!.startsWith(this.#draft)) return this.#entries[(this.#cursor = i)]!
    }
    return null
  }

  newer(): string | null {
    if (this.#cursor === this.#entries.length) return null
    for (let i = this.#cursor + 1; i < this.#entries.length; i++) {
      if (this.#entries[i]!.startsWith(this.#draft)) return this.#entries[(this.#cursor = i)]!
    }
    this.#cursor = this.#entries.length
    return this.#draft
  }
}
