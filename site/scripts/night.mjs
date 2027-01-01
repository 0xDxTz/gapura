// The gate at night as a picture, with the panel in its light: what Night.astro
// does in the page, for the image that chats show and for the README.
import { readFileSync } from 'node:fs'
import { stripTypeScriptTypes } from 'node:module'
import { fileURLToPath } from 'node:url'
import sharp from 'sharp'
import { emblemTile } from '../../web/src/lib/emblem.ts'

// The gate is drawn by GateWalls.svelte; its numbers are read from there, so there is one gate.
const gate = readFileSync(fileURLToPath(new URL('../../web/src/frame/GateWalls.svelte', import.meta.url)), 'utf8')
const code = stripTypeScriptTypes(gate.match(/<script lang="ts">([\s\S]*?)<\/script>/)[1])
const { outline, courses } = new Function(`${code}; return { outline, courses }`)()
const tile = emblemTile({ motif: 'kawung', scheme: 0, cut: 0, flip: false })

const stops = (list) => list.map(([at, color, opacity = 1]) => `<stop offset="${at}" stop-color="${color}" stop-opacity="${opacity}"/>`).join('')
/** From the opening outwards, in the coordinates of the gate. */
const along = (id, y1, y2, list) => `<linearGradient id="${id}" gradientUnits="userSpaceOnUse" x1="0" y1="${y1}" x2="400" y2="${y2}">${stops(list)}</linearGradient>`
const glow = (id, list) => `<radialGradient id="${id}">${stops(list)}</radialGradient>`

/**
 * `open`: from the middle to each half. `sun`: where the light is brightest.
 * `panel`: the screenshot, its width and where it begins. `front`: more SVG, above all of it.
 */
export async function withPanel(shot, { width: W, height: H, open, sun, panel, front = '' }) {
  const { width, height } = await sharp(shot).metadata()
  const [w, h, x] = [panel.width, Math.round((panel.width * height) / width), (W - panel.width) / 2]
  const data = (await sharp(shot).resize(w * 2, h * 2).png().toBuffer()).toString('base64')
  const scale = H / 900
  const halves = (gap, paint) => [1, -1].map((side) => `<g transform="translate(${W / 2 + side * gap} 0) scale(${side * scale} ${scale})">${paint}</g>`).join('')
  const light = (id, rx, ry, y) => `<ellipse cx="${W / 2}" cy="${y}" rx="${rx}" ry="${ry}" fill="url(#${id})"/>`
  const svg = `<svg xmlns="http://www.w3.org/2000/svg" width="${W}" height="${H}">
    <defs>
      ${along('stone', 560, 430, [[0, '#8a6a2c'], [0.05, '#4d431f'], [0.2, '#232a1c'], [0.55, '#121a16'], [1, '#0c1210']])}
      ${along('edge', 500, 360, [[0, '#ffe2a0'], [0.14, '#c99b47'], [0.45, '#4b4a30'], [1, '#22302a']])}
      ${along('carved', 560, 430, [[0, '#3a3318'], [0.3, '#141b15'], [1, '#090e0c']])}
      ${glow('core', [[0, '#ffeec4', 0.72], [0.5, '#ffce70', 0.3], [1, '#ffce70', 0]])}
      ${glow('halo', [[0, '#ffbe54', 0.66], [0.46, '#e29e34', 0.3], [1, '#e29e34', 0]])}
      ${glow('air', [[0, '#ce9030', 0.24], [1, '#ce9030', 0]])}
      ${glow('shade', [[0, '#060a08', 0.92], [0.4, '#060a08', 0.82], [0.74, '#060a08', 0.36], [1, '#060a08', 0]])}
      ${glow('near', [[0, '#fff'], [1, '#fff', 0]])}
      <mask id="lit">${light('near', open * 1.5, H * 0.4, sun + H * 0.02)}</mask>
      <pattern id="batik" width="${tile.width}" height="${tile.height}" patternUnits="userSpaceOnUse" patternTransform="scale(1.3)">${tile.shapes.map((s) => `<path fill="#ffe2a0" fill-opacity="0.07" d="${s.d}"/>`).join('')}</pattern>
      <linearGradient id="ground" x1="0" y1="0" x2="0" y2="1">${stops([[0.55, '#060a08', 0], [1, '#060a08']])}</linearGradient>
      <clipPath id="round"><rect x="${x}" y="${panel.top}" width="${w}" height="${h}" rx="14"/></clipPath>
      <filter id="soft" x="-20%" y="-30%" width="140%" height="160%"><feGaussianBlur stdDeviation="34"/></filter>
    </defs>
    <rect width="${W}" height="${H}" fill="#060a08"/>
    ${halves(open + W * 0.15, `<path fill="#0a110e" stroke="#16211c" stroke-width="1.5" d="${outline}"/>`)}
    ${light('air', open * 2.7, H * 0.74, sun + H * 0.15)}${light('halo', open * 1.5, H * 0.46, sun + H * 0.06)}${light('core', open * 1.1, H * 0.2, sun)}
    <rect width="${W}" height="${H}" fill="url(#batik)" mask="url(#lit)"/>
    ${light('shade', open * 1.3, sun * 0.85, sun * 0.3)}
    ${halves(open, `<path fill="url(#stone)" stroke="url(#edge)" stroke-width="1.6" d="${outline}"/><path fill="url(#carved)" stroke="url(#edge)" stroke-width="1.3" d="${courses}"/>`)}
    <rect width="${W}" height="${H}" fill="url(#ground)"/>
    <rect x="${x + 10}" y="${panel.top - 22}" width="${w - 20}" height="${h * 0.5}" rx="40" fill="#ffc864" fill-opacity="0.5" filter="url(#soft)"/>
    <image href="data:image/png;base64,${data}" x="${x}" y="${panel.top}" width="${w}" height="${h}" clip-path="url(#round)"/>
    <rect x="${x - 0.75}" y="${panel.top - 0.75}" width="${w + 1.5}" height="${h + 1.5}" rx="14.5" fill="none" stroke="#ffe8b4" stroke-opacity="0.65" stroke-width="1.5"/>
    ${front}
  </svg>`
  return sharp(Buffer.from(svg), { limitInputPixels: false, unlimited: true }).png().toBuffer()
}
