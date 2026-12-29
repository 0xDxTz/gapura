import { en } from './en'
import { id } from './id'

/** The shape of en.ts with any text in it: a missing or extra key in another language fails `npm run check`. */
export type Copy = typeof en
export type Lang = 'en' | 'id'
export const LANGS = ['en', 'id'] as const satisfies readonly Lang[]

const all: Record<Lang, Copy> = { en, id }
export const copy = (lang: Lang) => all[lang]
export const other = (lang: Lang): Lang => (lang === 'en' ? 'id' : 'en')
