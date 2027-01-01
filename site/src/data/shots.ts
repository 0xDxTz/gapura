import { readFileSync } from 'node:fs'
import type { Lang } from '../i18n'
import { at } from './site'

interface Size { width: number; height: number; alt: Record<Lang, string> }
const index = JSON.parse(readFileSync('src/data/shots.json', 'utf8')) as Record<'server' | 'phone-server', Size>

/** A screenshot in the page's language, made by scripts/shots.mjs. All are dark, as is the first screen. */
export const shot = (name: keyof typeof index, lang: Lang) => ({ ...index[name], alt: index[name].alt[lang], src: (type: 'avif' | 'webp') => at(`shots/${name}-${lang}.${type}`) })
