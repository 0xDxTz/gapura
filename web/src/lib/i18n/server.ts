/**
 * Turns a table such as id.server.ts into a translator. Several sentences that Go put together are translated one by
 * one. What is not known passes through, whole: half a translation reads worse than none.
 */
export function translator(table: Record<string, string>): (message: string) => string {
  const patterns = Object.entries(table)
    .filter(([from]) => from.includes('%'))
    .map(([from, to]) => {
      const source = from.replace(/[.*+?^${}()|[\]\\]/g, '\\$&').replace(/%d/g, '(-?\\d+)').replace(/%[sqv]/g, '(.*?)')
      return [new RegExp(`^${source}$`), to] as const
    })
  const whole = (message: string) => {
    const exact = table[message]
    if (exact) return exact
    for (const [pattern, to] of patterns) {
      const found = pattern.exec(message)
      if (found) return to.replace(/\{(\d)\}/g, (_, n: string) => found[Number(n)] ?? '')
    }
  }
  return (message) => {
    const known = whole(message)
    if (known !== undefined) return known
    const sentences = message.split(/(?<=[.?!]) (?=\p{Lu})/u).map(whole)
    return sentences.includes(undefined) ? message : sentences.join(' ')
  }
}
