/**
 * Draws the night behind the gate. Two uses:
 *
 *   node scripts/night.mjs     the sky of the first screen, src/assets/night/: light, batik and
 *                              the far gate in one flat picture, because browsers would have to
 *                              put all of that together anew for every frame while one scrolls
 *   withPanel()                the whole scene with the panel in it, for the image that chats show
 *                              and for the README
 */
import { mkdirSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import sharp from 'sharp'
import { HEIGHT, courses, outline } from '../../web/src/frame/gate.ts'
import { emblemTile } from '../../web/src/lib/emblem.ts'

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
  const scale = H / HEIGHT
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

/**
 * The sky alone. Lengths across are in units of --open, those down in parts of the height, so that
 * Night.astro can stretch it to any window: [rx, ry, y, stops of the gradient]. Wider than a window, to have
 * something left at the sides of a very wide one.
 */
async function sky({ width: W, height: H, open, lights, cloth, shade, far }, file, size) {
  const spot = ([rx, ry, y], fill) => `<ellipse cx="${W / 2}" cy="${y * H}" rx="${rx * open}" ry="${ry * H}" fill="${fill}"/>`
  const beam = H * 0.085
  const halves = far && [1, -1].map((side) => `<g transform="translate(${W / 2 + side * (open + far)} ${beam}) scale(${(side * (H - beam)) / HEIGHT} ${(H - beam) / HEIGHT})"><path fill="#0d1512" stroke="#1b2822" stroke-width="1.2" d="${outline}"/><path fill="#0d1512" stroke="#1b2822" d="${courses}"/></g>`).join('')
  const svg = `<svg xmlns="http://www.w3.org/2000/svg" width="${W}" height="${H}">
    <defs>
      ${lights.map((l, i) => glow(`light${i}`, l[3])).join('')}${glow('shade', shade[3])}${glow('white', [[0, '#fff'], [1, '#fff', 0]])}
      <mask id="lit">${spot(cloth, 'url(#white)')}</mask>
      <linearGradient id="down" x1="0" y1="0" x2="0" y2="1">${stops([[0.8, '#fff'], [1, '#fff', 0]])}</linearGradient>
      <mask id="air"><rect width="${W}" height="${H}" fill="url(#down)"/></mask>
      <pattern id="batik" width="${tile.width}" height="${tile.height}" patternUnits="userSpaceOnUse" patternTransform="rotate(${tile.rotate}) scale(1.05)">
        ${tile.shapes.map((s) => `<path fill="${{ figure: '#1f3d2b', detail: '#2f5a41' }[s.ink] ?? '#1f3d2b'}" d="${s.d}"/>`).join('')}</pattern>
    </defs>
    <rect width="${W}" height="${H}" fill="#060a08"/>
    ${halves ? `<g opacity="0.5" mask="url(#air)">${halves}</g>` : ''}
    <g style="isolation:isolate">
      ${lights.map((l, i) => spot(l, `url(#light${i})`)).reverse().join('')}
      <g mask="url(#lit)" opacity="0.55" style="mix-blend-mode:overlay"><rect width="${W}" height="${H}" fill="#12241a"/><rect width="${W}" height="${H}" fill="url(#batik)"/></g>
    </g>
    ${spot(shade, 'url(#shade)')}
  </svg>`
  const { size: bytes } = await sharp(Buffer.from(svg), { density: 72 }).resize(size).webp({ quality: 82, effort: 6, smartSubsample: true }).toFile(file)
  console.log(file.replace(/.*\//, '').padEnd(12), `${(bytes / 1000).toFixed(1)} kB`)
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  const to = (name) => fileURLToPath(new URL(`../src/assets/night/${name}`, import.meta.url))
  mkdirSync(to(''), { recursive: true })
  const dark = '#060a08'
  const wide = 1440
  await sky({
    width: wide * 1.5, height: 800, open: wide * 0.265, far: wide * 0.15,
    lights: [
      [1.15, 0.19, 0.57, [[0, '#ffeec4', 0.7], [0.46, '#ffce70', 0.28], [0.76, '#ffc662', 0.08], [1, '#ffc662', 0]]],
      [1.6, 0.46, 0.63, [[0, '#ffbe54', 0.62], [0.36, '#e8a63e', 0.33], [0.68, '#da9832', 0.1], [1, '#da9832', 0]]],
      [2.7, 0.74, 0.74, [[0, '#ce9030', 0.2], [0.56, '#ce9030', 0.06], [1, '#ce9030', 0]]],
    ],
    cloth: [1.5, 0.4, 0.58],
    shade: [1.3, 0.4, 0.19, [[0, dark, 0.92], [0.4, dark, 0.82], [0.74, dark, 0.36], [1, dark, 0]]],
  }, to('wide.webp'), { width: 1728 })
  // On a phone everything is measured from the top, in a strip of 700 pixels.
  const narrow = 390
  await sky({
    width: narrow, height: 700, open: narrow,
    lights: [
      [0.62, 120 / 700, 400 / 700, [[0, '#ffeec4', 0.62], [0.56, '#ffce70', 0.2], [1, '#ffce70', 0]]],
      [0.96, 330 / 700, 430 / 700, [[0, '#ffbe54', 0.6], [0.44, '#e29e34', 0.26], [1, '#e29e34', 0]]],
    ],
    cloth: [0.7, 260 / 700, 430 / 700],
    shade: [0.74, 230 / 700, 175 / 700, [[0, dark, 0.9], [0.5, dark, 0.74], [1, dark, 0]]],
  }, to('narrow.webp'), { width: 585 })
  // Dark gradients show steps on most screens; a little noise hides them.
  const [edge, grain] = [96, []]
  let seed = 20261231
  for (let i = 0; i < edge * edge; i++) {
    seed = (Math.imul(seed, 1664525) + 1013904223) >>> 0
    grain.push(255, 230, 178, (seed >>> 24) % 6)
  }
  await sharp(Buffer.from(grain), { raw: { width: edge, height: edge, channels: 4 } }).png({ palette: true, colors: 8, effort: 10, dither: 0 }).toFile(to('grain.png'))
}
