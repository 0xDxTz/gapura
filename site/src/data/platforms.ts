/**
 * Where Gapura runs, for the data that search engines read.
 * When a port is done, change its state here, and look over `install`,
 * `why` and `compare` in src/i18n. 'minecraft': new there,
 * and only Minecraft and your own programs have a server for that system.
 */
export const platforms: { name: string; state: 'works' | 'minecraft' | 'progress' }[] = [
  { name: 'Linux', state: 'works' },
  { name: 'Windows', state: 'minecraft' },
  { name: 'macOS', state: 'minecraft' },
]
const working = platforms.filter((p) => p.state !== 'progress').map((p) => p.name)

export const operatingSystem = working.join(', ')
