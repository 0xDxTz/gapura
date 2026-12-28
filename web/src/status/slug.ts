/** "/status/midgard" -> "midgard"; null for any other address. */
export function slugOf(path: string): string | null {
  const found = /\/status\/([^/]+)\/?$/.exec(path)
  if (!found) return null
  try {
    return decodeURIComponent(found[1]!)
  } catch {
    return null
  }
}
