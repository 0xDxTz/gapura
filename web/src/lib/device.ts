/** Names the browser and system of a session from its User-Agent. Good enough to recognise your own devices. */
export interface Device {
  /** Product names are the same in every language. Empty when unknown. */
  browser: string
  system: string
  kind: 'desktop' | 'phone' | 'program'
}

// Order matters: Edge and Opera also say Chrome, Chrome also says Safari.
const BROWSERS: [RegExp, string][] = [
  [/\bEdgA?\//, 'Edge'], [/\bOPR\//, 'Opera'], [/\bSamsungBrowser\//, 'Samsung Internet'], [/\bVivaldi\//, 'Vivaldi'],
  [/\b(Firefox|FxiOS)\//, 'Firefox'], [/(Chrome|CriOS)\//, 'Chrome'], [/\bSafari\//, 'Safari'],
]
const SYSTEMS: [RegExp, string][] = [
  [/iPhone/, 'iPhone'], [/iPad/, 'iPad'], [/Android/, 'Android'], [/Windows/, 'Windows'], [/CrOS/, 'ChromeOS'],
  [/Mac OS X|Macintosh/, 'macOS'], [/Linux/, 'Linux'],
]
const name = (table: [RegExp, string][], agent: string) => table.find(([pattern]) => pattern.test(agent))?.[1] ?? ''

export function device(agent: string): Device {
  const browser = name(BROWSERS, agent)
  const system = name(SYSTEMS, agent)
  if (!browser) return { browser: /^[\w.-]+/.exec(agent)?.[0] ?? '', system, kind: 'program' }
  return { browser, system, kind: /Mobile|iPhone|Android/.test(agent) ? 'phone' : 'desktop' }
}
