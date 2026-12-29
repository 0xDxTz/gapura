// Cuts the two fonts down to the letters of the page and writes them to
// src/generated. All weights stay: the files remain variable.
import { mkdirSync, readFileSync, readdirSync, writeFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import subset from 'subset-font'

const at = (path) => fileURLToPath(new URL(`../${path}`, import.meta.url))
const ascii = Array.from({ length: 95 }, (_, i) => String.fromCharCode(32 + i)).join('')
const used = readdirSync(at('src/i18n')).map((f) => readFileSync(at(`src/i18n/${f}`), 'utf8')).join('')
const text = [...new Set(`${ascii}${used}–…·×→←’“”éèüöäñç`)].join('')

mkdirSync(at('src/generated'), { recursive: true })
for (const [name, axes] of [['plus-jakarta-sans', { min: 400, max: 800 }], ['jetbrains-mono', { min: 400, max: 700 }]]) {
  const source = readFileSync(at(`node_modules/@fontsource-variable/${name}/files/${name}-latin-wght-normal.woff2`))
  const out = await subset(source, text, { targetFormat: 'woff2', variationAxes: { wght: axes } })
  writeFileSync(at(`src/generated/${name}.woff2`), out)
  console.log(`${name}: ${source.length} -> ${out.length} bytes`)
}
