/** Path patterns: "/servers/:id/files". Pure, so it can be tested without a browser. */

/** { id: string } for "/servers/:id". */
export type Params<P extends string> = P extends `${string}:${infer Name}/${infer Rest}`
  ? { [K in Name]: string } & Params<`/${Rest}`>
  : P extends `${string}:${infer Name}`
    ? { [K in Name]: string }
    : unknown

export function match(pattern: string, path: string): Record<string, string> | null {
  const want = split(pattern)
  const have = split(path)
  if (want.length !== have.length) return null
  const params: Record<string, string> = {}
  for (const [i, part] of want.entries()) {
    const value = have[i]!
    if (part.startsWith(':')) {
      try {
        params[part.slice(1)] = decodeURIComponent(value)
      } catch {
        return null // malformed escape: no such page
      }
    } else if (part !== value) return null
  }
  return params
}

export function fill(pattern: string, params: Record<string, string>): string {
  return pattern.replace(/:(\w+)/g, (_, name: string) => encodeURIComponent(params[name] ?? ''))
}

/** The first matching pattern wins, but fixed parts beat parameters ("/servers/new" over "/servers/:id"). */
export function find<R extends { path: string }>(
  routes: Record<string, R>,
  path: string,
): { name: string; params: Record<string, string> } | null {
  let best: { name: string; params: Record<string, string> } | null = null
  for (const [name, route] of Object.entries(routes)) {
    const params = match(route.path, path)
    if (params && (!best || Object.keys(params).length < Object.keys(best.params).length)) best = { name, params }
  }
  return best
}

const split = (path: string) => path.split('/').filter(Boolean)
