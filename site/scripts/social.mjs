// Draws public/social-{en,id}.jpg, the picture that chats show for a link: the
// gate at night with the first sentence of the page, and the panel below it.
// Text becomes outlines, so it needs no installed font.
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import * as fontkit from 'fontkit'
import sharp from 'sharp'
import { withPanel } from './night.mjs'

const at = (path) => fileURLToPath(new URL(`../${path}`, import.meta.url))
const [W, H] = [1200, 630]
const font = fontkit.create(readFileSync(at('node_modules/@fontsource-variable/plus-jakarta-sans/files/plus-jakarta-sans-latin-wght-normal.woff2')))

/** One centred line of text as a path. */
function line(text, { y, size, weight, fill, tracking }) {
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
const logo = '<path d="M14.2 2.5 11.6 6.4V10H8.8v4.7H6.2v5H3.8v4.8H1.5v5h12.7z"/><path d="m17.8 2.5 2.6 3.9V10h2.8v4.7h2.6v5h2.4v4.8h2.3v5H17.8z"/>'

for (const lang of ['en', 'id']) {
  const { [lang]: copy } = await import(`../src/i18n/${lang}.ts`)
  const front = `
    <g transform="translate(514 34) scale(1.3)" fill="#dcb25a">${logo}</g>
    <g transform="translate(26 0)">${line('Gapura', { y: 66, size: 33, weight: 700, tracking: -0.025, fill: '#eaf0ea' })}</g>
    ${copy.hero.title.map((text, i) => line(text, { y: 148 + i * 66, size: 65, weight: 700, tracking: -0.045, fill: '#eaf0ea' })).join('')}`
  const picture = await withPanel(readFileSync(at(`public/shots/server-${lang}.webp`)), { width: W, height: H, open: 322, sun: 285, panel: { width: 1000, top: 262 }, front })
  await sharp(picture).jpeg({ quality: 88, chromaSubsampling: '4:4:4', mozjpeg: true }).toFile(at(`public/social-${lang}.jpg`))
}
console.log('social images: public/social-en.jpg, public/social-id.jpg')
