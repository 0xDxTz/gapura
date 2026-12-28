/** localStorage that shrugs when it is blocked or full. Keys share one prefix. */
export function load<T>(key: string, fallback: T): T {
  try {
    const raw = localStorage.getItem(`gapura.${key}`)
    return raw === null ? fallback : (JSON.parse(raw) as T)
  } catch {
    return fallback
  }
}

export function save(key: string, value: unknown): void {
  try {
    localStorage.setItem(`gapura.${key}`, JSON.stringify(value))
  } catch {
    // A preference that does not stick is not worth an error.
  }
}
