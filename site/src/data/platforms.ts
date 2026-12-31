/**
 * Where Gapura runs, for the whole page: the row under the headline, the
 * comparison, the description for search engines. When a port is done, change
 * its state to 'works' here, and look over `install` in src/i18n.
 */
export const platforms: { name: string; state: 'works' | 'progress' }[] = [
  { name: 'Linux', state: 'works' },
  { name: 'Windows', state: 'progress' },
  { name: 'macOS', state: 'progress' },
]
const working = platforms.filter((p) => p.state === 'works').map((p) => p.name)

/** "Linux", later "Linux and Windows" or "Linux, Windows, and macOS". */
export const systems = (lang: 'en' | 'id') => new Intl.ListFormat(lang === 'en' ? 'en-GB' : lang).format(working)
export const operatingSystem = working.join(', ')
