import type { APIRoute } from 'astro'
import { page } from '../data/site'
import { LANGS, type Lang } from '../i18n'

/** Empty without SITE_URL: a sitemap needs absolute addresses. */
export const GET: APIRoute = ({ site }) => {
  const url = (lang: Lang, path: string) => new URL(page(lang, path), site).href
  const entry = (path: string) => (lang: Lang) =>
    `  <url>\n    <loc>${url(lang, path)}</loc>\n${LANGS.map((l) => `    <xhtml:link rel="alternate" hreflang="${l}" href="${url(l, path)}"/>`).join('\n')}\n  </url>`
  return new Response(
    `<?xml version="1.0" encoding="UTF-8"?>\n<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9" xmlns:xhtml="http://www.w3.org/1999/xhtml">\n${site ? ['', 'compare/'].flatMap((path) => LANGS.map(entry(path))).join('\n') : ''}\n</urlset>\n`,
  )
}
