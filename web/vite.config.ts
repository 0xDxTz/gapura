import { svelte } from '@sveltejs/vite-plugin-svelte'
import { copyFileSync } from 'node:fs'
import { join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { defineConfig, type Plugin } from 'vitest/config'

const at = (path: string) => fileURLToPath(new URL(path, import.meta.url))

// Static hosts answer deep links with 404.html; serving the app there makes them work.
const spaFallback = (): Plugin => {
  let out = ''
  return {
    name: 'spa-fallback',
    configResolved: ({ root, build }) => void (out = resolve(root, build.outDir)),
    closeBundle: () => copyFileSync(join(out, 'index.html'), join(out, '404.html')),
  }
}

export default defineConfig(({ mode, command }) => {
  const demo = mode === 'demo'
  // The public page of a server is built apart, into the same directory: `vite build --mode status`.
  const status = mode === 'status'
  return {
    // The demo lives in a sub-directory of the project page.
    base: demo && command === 'build' ? (process.env.DEMO_BASE ?? '/game-panel/demo/') : '/',
    plugins: [svelte(), demo && command === 'build' && spaFallback()],
    resolve: { alias: { $lib: at('src/lib'), $ui: at('src/lib/ui') } },
    define: {
      // Compile-time constants, so the mock and the kit page cannot reach a production bundle.
      __MOCK__: JSON.stringify(demo || mode === 'mock'),
      __KIT__: JSON.stringify(mode !== 'production' && !status),
    },
    server: {
      port: 5173,
      proxy: mode === 'mock' ? undefined : { '/api': { target: 'http://127.0.0.1:8420', ws: true } },
    },
    build: {
      outDir: demo ? 'dist-demo' : 'dist',
      target: ['chrome125', 'firefox128', 'safari18'],
      // Everything is served from the binary next door; inlining only bloats the entry.
      assetsInlineLimit: 0,
      ...(status && { emptyOutDir: false, copyPublicDir: false }),
      rolldownOptions: {
        ...(status && { input: at('status.html') }),
        output: {
          // One file for what every visit needs, instead of a dozen small shared ones.
          codeSplitting: { groups: [{ name: status ? 'status' : 'app', tags: ['$initial'], includeDependenciesRecursively: false }] },
        },
      },
    },
    test: { include: ['test/**/*.test.ts'] },
  }
})
