/**
 * Which rows are picked, the way every desktop file manager does it: a click
 * picks one, Ctrl adds, Shift picks a range from the last row picked on its own.
 */
export class Selection {
  picked = $state.raw<ReadonlySet<string>>(new Set())
  /** The row the keyboard stands on. */
  cursor = $state<string | null>(null)
  #anchor: string | null = null

  get size() {
    return this.picked.size
  }
  has(path: string) {
    return this.picked.has(path)
  }

  only(path: string) {
    this.picked = new Set([path])
    this.cursor = this.#anchor = path
  }

  toggle(path: string) {
    const next = new Set(this.picked)
    if (!next.delete(path)) next.add(path)
    this.picked = next
    this.cursor = this.#anchor = path
  }

  /** From the anchor to `path`, in the order the rows are shown. */
  extend(order: readonly string[], path: string) {
    const from = this.#anchor === null ? -1 : order.indexOf(this.#anchor)
    if (from < 0) return this.only(path)
    const to = order.indexOf(path)
    this.picked = new Set(order.slice(Math.min(from, to), Math.max(from, to) + 1))
    this.cursor = path
  }

  all(order: readonly string[]) {
    this.picked = new Set(order)
  }

  clear() {
    if (this.picked.size) this.picked = new Set()
  }

  /** Stands on a row without picking it, e.g. the folder one just came out of. */
  stand(path: string | null) {
    this.clear()
    this.cursor = this.#anchor = path
  }

  /** Forgets rows that are gone. */
  prune(order: readonly string[]) {
    const there = new Set(order)
    if ([...this.picked].some((path) => !there.has(path))) this.picked = new Set([...this.picked].filter((p) => there.has(p)))
    if (this.cursor && !there.has(this.cursor)) this.cursor = null
    if (this.#anchor && !there.has(this.#anchor)) this.#anchor = null
  }
}
