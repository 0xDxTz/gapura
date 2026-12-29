import svelte from '@astrojs/svelte'
import { defineConfig } from 'astro/config'
import { fileURLToPath } from 'node:url'

const web = fileURLToPath(new URL('../web/src', import.meta.url))

export default defineConfig({
  // Only for absolute addresses (canonical, social image, sitemap). Unset, none are written.
  site: process.env.SITE_URL || undefined,
  base: process.env.SITE_BASE || '/',
  trailingSlash: 'ignore',
  i18n: { locales: ['en', 'id'], defaultLocale: 'en' },
  integrations: [svelte()],
  build: { inlineStylesheets: 'never' },
  devToolbar: { enabled: false },
  vite: {
    // The gate, the emblem and the colours are the product's own files.
    resolve: { alias: { $lib: `${web}/lib`, $web: web }, dedupe: ['svelte'] },
    server: { fs: { allow: ['..'] } },
    build: { assetsInlineLimit: 0, cssTarget: ['chrome125', 'firefox128', 'safari18'] },
  },
})
