import * as format from '$lib/format'
import { load, save } from '$lib/storage'
import type { en } from './en'
import type { activity } from './en.activity'
import type { admin } from './en.admin'
import type { report } from './en.report'
import type { tabs } from './en.tabs'
import type { world } from './en.world'
import { translator } from './server'

/** A plain text, or one per plural form, chosen by the variable `n`. */
export type Text = string | { one: string; other: string }

export type Locale = 'en' | 'id'
type English = typeof en & typeof admin & typeof tabs & typeof activity & typeof report & typeof world
export type Key = keyof English
export type BaseMessages = Record<keyof typeof en, Text>
export type AdminMessages = Record<keyof typeof admin, Text>
export type TabsMessages = Record<keyof typeof tabs, Text>
export type ActivityMessages = Record<keyof typeof activity, Text>
export type ReportMessages = Record<keyof typeof report, Text>
export type WorldMessages = Record<keyof typeof world, Text>
export type Messages = BaseMessages & AdminMessages & TabsMessages & ActivityMessages & ReportMessages & WorldMessages

type Names<S> = S extends `${string}{${infer Name}}${infer Rest}` ? Name | Names<Rest> : never
type VarsOf<M> = M extends string ? Names<M> : M extends { one: infer A; other: infer B } ? 'n' | Names<A> | Names<B> : never
/** Requires exactly the variables that the English text names. */
type Args<K extends Key> = [VarsOf<English[K]>] extends [never]
  ? []
  : [vars: Record<VarsOf<English[K]>, string | number>]

/** Keys whose text has no variables: for tables of labels. */
export type PlainKey = { [K in Key]: [VarsOf<English[K]>] extends [never] ? K : never }[Key]

/** Sentences of the panel, which come in English, and what they are in another language. */
type Sentences = Record<string, string>

// Both on demand, so that nobody downloads a language they do not read.
const loaders: Record<Locale, () => Promise<[BaseMessages, Sentences]>> = {
  en: async () => [(await import('./en')).en, {}],
  id: async () => {
    const [{ id }, { server }] = await Promise.all([import('./id'), import('./id.server')])
    return [id, server]
  },
}

/** Text that not everybody needs; a route names its part, see routes.ts. */
const parts = {
  admin: { en: async () => (await import('./en.admin')).admin, id: async () => (await import('./id.admin')).admin },
  server: { en: async () => (await import('./en.tabs')).tabs, id: async () => (await import('./id.tabs')).tabs },
  /** What templates say. It has no keys, only sentences. */
  games: { en: async () => ({}), id: async () => ({}) },
  activity: { en: async () => (await import('./en.activity')).activity, id: async () => (await import('./id.activity')).activity },
  /** Of a dialog that few people ever open. */
  report: { en: async () => (await import('./en.report')).report, id: async () => (await import('./id.report')).report },
  world: { en: async () => (await import('./en.world')).world, id: async () => (await import('./id.world')).world },
} satisfies Record<string, Record<Locale, () => Promise<Partial<Messages>>>>
export type Part = keyof typeof parts
/** Sentences that only come up on the pages of a part. English needs none. */
const sentences: Partial<Record<Part, Partial<Record<Locale, () => Promise<Sentences>>>>> = {
  admin: { id: async () => (await import('./id.server.admin')).server },
  games: { id: async () => (await import('./id.games')).games },
  world: { id: async () => (await import('./id.server.world')).server },
}

class I18n {
  locale = $state<Locale>('en')
  messages = $state.raw({} as Messages)
  /** For sentences written by the panel, such as ApiError messages. They come in English. */
  server = (message: string) => this.#translate(message)
  /** For the text of a template on a page. Follows a change of the language. */
  game = (text: string) => (void this.messages, this.#translate(text))
  #sentences: Sentences = {}
  #translate = translator(this.#sentences)
  #plural = new Intl.PluralRules('en')
  #parts = new Map<Part, Promise<void>>()

  /** Loads the stored language, else the browser's. Call before the first render. */
  async boot() {
    const preferred: Locale = navigator.language.startsWith('id') ? 'id' : 'en'
    await this.set(load<Locale>('locale', preferred), false)
  }

  async set(locale: Locale, remember = true) {
    if (!(locale in loaders)) locale = 'en'
    const wanted = [...this.#parts.keys()]
    const [[base, said], more, moreSaid] = await Promise.all([
      loaders[locale](),
      Promise.all(wanted.map((part) => parts[part][locale]())),
      Promise.all(wanted.map((part) => sentences[part]?.[locale]?.())),
    ])
    this.messages = Object.assign({}, base, ...more)
    this.#learn(Object.assign({}, said, ...moreSaid))
    this.#plural = new Intl.PluralRules(locale)
    this.locale = locale
    document.documentElement.lang = locale
    if (remember) save('locale', locale)
  }

  #learn(all: Sentences) {
    this.#sentences = all
    this.#translate = translator(all)
  }

  /** Resolves once the texts of a part are there, now and in every language chosen later. */
  need(part: Part): Promise<void> {
    const load = async () => {
      const [more, said] = await Promise.all([parts[part][this.locale](), sentences[part]?.[this.locale]?.()])
      // Read only now: another part may have arrived meanwhile.
      this.messages = { ...this.messages, ...more }
      if (said) this.#learn({ ...this.#sentences, ...said })
    }
    if (!this.#parts.has(part)) this.#parts.set(part, load())
    return this.#parts.get(part)!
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
  compact: (n: number) => format.compact(i18n.locale, n),
  duration: format.duration,
  relative: (at: string | number | Date, now: number) => format.relative(i18n.locale, at, now),
  date: (at: string | number | Date) => format.date(i18n.locale, at),
  dateTime: (at: string | number | Date) => format.dateTime(i18n.locale, at),
  clock: format.clock,
}
