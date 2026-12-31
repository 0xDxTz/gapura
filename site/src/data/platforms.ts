/**
 * Where Gapura runs, for the whole page: the row under the headline, the
 * comparison, the description for search engines. When a port is done, change
 * its state here, and look over `install` in src/i18n. 'minecraft': new there,
 * and only Minecraft and your own programs have a server for that system.
 */
export const platforms: { name: string; state: 'works' | 'minecraft' | 'progress' }[] = [
  { name: 'Linux', state: 'works' },
  { name: 'Windows', state: 'minecraft' },
  { name: 'macOS', state: 'minecraft' },
]
const working = platforms.filter((p) => p.state !== 'progress').map((p) => p.name)

/** "Linux", later "Linux and Windows" or "Linux, Windows, and macOS". */
export const systems = (lang: 'en' | 'id') => new Intl.ListFormat(lang === 'en' ? 'en-GB' : lang).format(working)
export const operatingSystem = working.join(', ')
