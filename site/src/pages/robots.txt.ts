import type { APIRoute } from 'astro'
import { PUBLIC, at } from '../data/site'

export const GET: APIRoute = ({ site }) =>
  new Response(
    PUBLIC
      ? `User-agent: *\nDisallow: ${at('/demo/')}\n${site ? `\nSitemap: ${new URL(at('sitemap.xml'), site).href}\n` : ''}`
      : 'User-agent: *\nDisallow: /\n',
  )
