import * as format from '$lib/format'
import { load, save } from '$lib/storage'
import type { en } from './en'
import { translator } from './server'

/** A plain text, or one per plural form, chosen by the variable `n`. */
export type Text = string | { one: string; other: string }

export type Locale = 'en' | 'id'
export type Key = keyof typeof en
export type Messages = Record<Key, Text>

type Names<S> = S extends `${string}{${infer Name}}${infer Rest}` ? Name | Names<Rest> : never
type VarsOf<M> = M extends string ? Names<M> : M extends { one: infer A; other: infer B } ? 'n' | Names<A> | Names<B> : never
/** Requires exactly the variables that the English text names. */
type Args<K extends Key> = [VarsOf<(typeof en)[K]>] extends [never]
  ? []
  : [vars: Record<VarsOf<(typeof en)[K]>, string | number>]

/** Keys whose text has no variables: for tables of labels. */
export type PlainKey = { [K in Key]: [VarsOf<(typeof en)[K]>] extends [never] ? K : never }[Key]

type Translate = (message: string) => string

// Both on demand, so that nobody downloads a language they do not read.
const loaders: Record<Locale, () => Promise<[Messages, Translate]>> = {
  en: async () => [(await import('./en')).en, (message) => message],
  id: async () => {
    const [{ id }, { server }] = await Promise.all([import('./id'), import('./id.server')])
    return [id, translator(server)]
  },
}

class I18n {
  locale = $state<Locale>('en')
  messages = $state.raw({} as Messages)
  /** For sentences written by the panel, such as ApiError messages. They come in English. */
  server: Translate = (message) => message
  #plural = new Intl.PluralRules('en')

  /** Loads the stored language, else the browser's. Call before the first render. */
  async boot() {
    const preferred: Locale = navigator.language.startsWith('id') ? 'id' : 'en'
    await this.set(load<Locale>('locale', preferred), false)
  }

  async set(locale: Locale, remember = true) {
    if (!(locale in loaders)) locale = 'en'
    ;[this.messages, this.server] = await loaders[locale]()
    this.#plural = new Intl.PluralRules(locale)
    this.locale = locale
    document.documentElement.lang = locale
    if (remember) save('locale', locale)
  }

  text(key: Key, vars?: Record<string, string | number>): string {
    let text = this.messages[key]
    if (typeof text !== 'string') text = this.#plural.select(Number(vars?.n)) === 'one' ? text.one : text.other
    if (!vars) return text
    return text.replace(/\{(\w+)\}/g, (_, name: string) => {
      const value = vars[name]
      return typeof value === 'number' ? format.count(this.locale, value) : (value ?? '')
    })
  }
}

export const i18n = new I18n()

export function t<K extends Key>(key: K, ...args: Args<K>): string {
  return i18n.text(key, args[0])
}

/** The formatters of $lib/format in the current language. */
export const fmt = {
  bytes: (n: number) => format.bytes(i18n.locale, n),
  megabytes: (n: number) => format.megabytes(i18n.locale, n),
  percent: (n: number) => format.percent(i18n.locale, n),
  count: (n: number) => format.count(i18n.locale, n),
  decimal: (n: number) => format.decimal(i18n.locale, n),
  duration: format.duration,
  relative: (at: string | number | Date, now: number) => format.relative(i18n.locale, at, now),
  date: (at: string | number | Date) => format.date(i18n.locale, at),
  dateTime: (at: string | number | Date) => format.dateTime(i18n.locale, at),
  clock: format.clock,
}
