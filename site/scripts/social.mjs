// Draws public/social-{en,id}.png, the picture that chats show for a link:
// the gate with the first sentence of the page in it. Text becomes outlines,
// so it needs no installed font.
import { readFileSync } from 'node:fs'
import { stripTypeScriptTypes } from 'node:module'
import { fileURLToPath } from 'node:url'
import * as fontkit from 'fontkit'
import sharp from 'sharp'
import { emblemTile } from '../../web/src/lib/emblem.ts'

const at = (path) => fileURLToPath(new URL(`../${path}`, import.meta.url))
const [W, H] = [1200, 630]

// The gate is drawn by GateWalls.svelte; its numbers are read from there, so there is one gate.
const gate = readFileSync(at('../web/src/frame/GateWalls.svelte'), 'utf8')
const code = stripTypeScriptTypes(gate.match(/<script lang="ts">([\s\S]*?)<\/script>/)[1])
const { outline, courses } = new Function(`${code}; return { outline, courses }`)()

const font = fontkit.create(readFileSync(at('node_modules/@fontsource-variable/plus-jakarta-sans/files/plus-jakarta-sans-latin-wght-normal.woff2')))
/** One centred line of text as a path. */
function line(text, { y, size, weight, fill, tracking = 0 }) {
  const run = font.getVariation({ wght: weight }).layout(text, { liga: false })
  const scale = size / font.unitsPerEm
  const step = tracking * font.unitsPerEm
  const width = run.positions.reduce((sum, p) => sum + p.xAdvance + step, -step) * scale
  let x = 0
  const glyphs = run.glyphs.map((g, i) => {
    const p = run.positions[i]
    const d = `<path transform="translate(${x + p.xOffset} ${p.yOffset})" d="${g.path.toSVG()}"/>`
    x += p.xAdvance + step
    return d
  })
  return `<g fill="${fill}" transform="translate(${(W - width) / 2} ${y}) scale(${scale} ${-scale})">${glyphs.join('')}</g>`
}

const tile = emblemTile({ motif: 'kawung', scheme: 0, cut: 0, flip: false })
const ink = { ground: '#12241a', figure: '#1f3d2b', detail: '#2f5a41' }
const open = 392
const scale = (H - 14) / 900
const half = `<g fill="#18211d" stroke="#3a4a43" stroke-width="1.8"><path d="${outline}"/><path fill="#121a17" d="${courses}"/></g>`
const logo = '<path d="M14.2 2.5 11.6 6.4V10H8.8v4.7H6.2v5H3.8v4.8H1.5v5h12.7z"/><path d="m17.8 2.5 2.6 3.9V10h2.8v4.7h2.6v5h2.4v4.8h2.3v5H17.8z"/>'

for (const lang of ['en', 'id']) {
  const { [lang]: copy } = await import(`../src/i18n/${lang}.ts`)
  const lines = copy.meta.social
  const [l, r] = [W / 2 - open, W / 2 + open]
  const steps = [[0, 78], [98, 116], [196, 154]]
  const cloth = `M${l} 0H${r}V${steps[0][1]}H${r - 98}V${steps[1][1]}H${r - 196}V${steps[2][1]}H${l + 196}V${steps[1][1]}H${l + 98}V${steps[0][1]}H${l}z`
  const svg = `<svg xmlns="http://www.w3.org/2000/svg" width="${W}" height="${H}">
    <defs><pattern id="b" width="${tile.width}" height="${tile.height}" patternUnits="userSpaceOnUse" patternTransform="translate(600 77) rotate(${tile.rotate}) scale(1.35)">
      ${tile.shapes.map((s) => `<path fill="${ink[s.ink]}" d="${s.d}"/>`).join('')}</pattern></defs>
    <rect width="${W}" height="${H}" fill="#0e1412"/>
    <path fill="${ink.ground}" d="${cloth}"/><path fill="url(#b)" d="${cloth}"/>
    <g transform="translate(${r} 14) scale(${scale})">${half}</g>
    <g transform="translate(${l} 14) scale(${-scale} ${scale})">${half}</g>
    ${lines.slice(0, 2).map((text, i) => line(text, { y: 282 + i * 90, size: 86, weight: 700, tracking: -0.042, fill: '#eaf0ea' })).join('')}
    ${line(lines[2], { y: 436, size: 33, weight: 500, tracking: -0.015, fill: '#a9b8ae' })}
    <g transform="translate(503 514) scale(1.55)" fill="#dcb25a">${logo}</g>
    <g transform="translate(40 0)">${line('Gapura', { y: 553, size: 40, weight: 700, tracking: -0.025, fill: '#eaf0ea' })}</g>
  </svg>`
  await sharp(Buffer.from(svg)).png({ palette: true, quality: 90 }).toFile(at(`public/social-${lang}.png`))
}
console.log('social images: public/social-en.png, public/social-id.png')
