/**
 * Small search for lists of names. Every word of the query must appear in
 * one of the texts; matches at the start of a word rank first, then earlier texts.
 */
export function search<T>(items: readonly T[], query: string, texts: (item: T) => string[]): T[] {
  const words = query.toLowerCase().split(/\s+/).filter(Boolean)
  if (!words.length) return [...items]
  const scored: { item: T; score: number }[] = []
  for (const item of items) {
    const haystacks = texts(item).map((text) => text.toLowerCase())
    let score = 0
    const all = words.every((word) => {
      let best = 0
      haystacks.forEach((text, i) => (best = Math.max(best, rate(text, word) / (i + 1))))
      score += best
      return best > 0
    })
    if (all) scored.push({ item, score })
  }
  return scored.sort((a, b) => b.score - a.score).map((s) => s.item)
}

function rate(text: string, word: string): number {
  const at = text.indexOf(word)
  if (at === 0) return 100
  if (at > 0) return /[\s\-_./:(]/.test(text[at - 1]!) ? 80 : 50
  // "rn" finds "Rust Nusantara".
  const initials = text.split(/[\s\-_./:(]+/).map((part) => part[0] ?? '').join('')
  return word.length > 1 && initials.includes(word) ? 40 : 0
}
