/** What a build is for. Everything comes from the environment; see README.md. */
export const REPO = 'https://github.com/0xDxTz/gapura'
export const RELEASES = `${REPO}/releases/latest/download`

/** Set for the launch: lets search engines in, and refuses placeholders. */
export const PUBLIC = process.env.SITE_PUBLIC === '1'

const base = import.meta.env.BASE_URL
/** An address inside this site, wherever it is hosted. */
export const at = (path: string) => `${base.replace(/\/$/, '')}/${path.replace(/^\//, '')}`
/** `path` inside a language, such as 'compare/'. */
export const page = (lang: 'en' | 'id', path = '') => at(`${lang === 'en' ? '/' : '/id/'}${path}`)
export const compare = (lang: 'en' | 'id') => page(lang, 'compare/')
export const demo = (lang: 'en' | 'id', open?: string) =>
  at(`/demo/?lang=${lang}${open ? `&open=${encodeURIComponent(open)}` : ''}`)
/** A file of the repository, as people read it. */
export const repo = (path: string) => `${REPO}/blob/main/${path}`
