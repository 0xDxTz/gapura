export interface Opening {
  lang?: 'en' | 'id'
  theme?: string
  /** The address without the wishes, and with the page that was asked for. */
  url: string
}

const pick = <T extends string>(value: string | null, known: readonly T[]) => known.find((k) => k === value)

/** Reads ?lang, ?theme and ?open; null when the address asks for nothing. `root` is where the demo lives, without a slash at the end. */
export function opening(address: string, root: string): Opening | null {
  const url = new URL(address)
  const query = url.searchParams
  if (!['lang', 'theme', 'open', 'mock'].some((name) => query.has(name))) return null
  const lang = pick(query.get('lang'), ['en', 'id'])
  const theme = pick(query.get('theme'), ['dark', 'light', 'system'])
  const page = query.get('open')
  for (const name of ['lang', 'theme', 'open', 'mock']) query.delete(name)
  if (page?.startsWith('/')) {
    // Only ever a page of the demo: "//elsewhere.example" stays a path in here.
    const [path = '', search = ''] = page.split('#')[0]!.split(/\?(.*)/s)
    url.pathname = `${root}/${path.replace(/^\/+/, '')}`
    url.search = search
  }
  return { lang, theme, url: url.pathname + url.search }
}
