import { existsSync, readFileSync } from 'node:fs'
import type { Lang } from '../i18n'
import { PUBLIC, at } from './site'

export type ShotName = 'home' | 'console' | 'files' | 'plugins' | 'plugins-list' | 'backups' | 'status' | 'create' | 'phone-home' | 'phone-console'
export type Scheme = 'dark' | 'light'
interface Size { width: number; height: number; alt: Record<Lang, string> }

const index: Record<string, Size> = existsSync('src/data/shots.json')
  ? (JSON.parse(readFileSync('src/data/shots.json', 'utf8')) as Record<string, Size>)
  : {}

/** A screenshot in the page's language, or null while it does not exist. A public build insists on it. */
export function shot(name: ShotName, lang: Lang) {
  const size = index[name]
  const file = (scheme: Scheme, type: string) => `shots/${name}-${scheme}-${lang}.${type}`
  const missing = (['dark', 'light'] as const).flatMap((s) => ['avif', 'webp'].map((t) => file(s, t))).filter((f) => !existsSync(`public/${f}`))
  if (!size || missing.length) {
    if (PUBLIC) throw new Error(`SITE_PUBLIC=1, but a screenshot is missing: ${missing.join(', ') || `${name} in shots.json`}`)
    return null
  }
  return { ...size, alt: size.alt[lang], src: (scheme: Scheme, type: string) => at(file(scheme, type)) }
}
