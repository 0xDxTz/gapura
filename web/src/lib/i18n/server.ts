/** Turns a table such as id.server.ts into a translator. Unknown sentences pass through. */
export function translator(table: Record<string, string>): (message: string) => string {
  const patterns = Object.entries(table)
    .filter(([from]) => from.includes('%'))
    .map(([from, to]) => {
      const source = from.replace(/[.*+?^${}()|[\]\\]/g, '\\$&').replace(/%d/g, '(-?\\d+)').replace(/%[sqv]/g, '(.*?)')
      return [new RegExp(`^${source}$`), to] as const
    })
  return (message) => {
    const exact = table[message]
    if (exact) return exact
    for (const [pattern, to] of patterns) {
      const found = pattern.exec(message)
      if (found) return to.replace(/\{(\d)\}/g, (_, n: string) => found[Number(n)] ?? '')
    }
    return message
  }
}
