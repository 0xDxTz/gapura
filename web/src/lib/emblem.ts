/**
 * The emblem: a piece of batik geometry derived from a short seed the server
 * carries (its id, unless someone picked another pattern). Six classic motifs, each in a few cuts
 * and four colourings, all tinted by the template's colour (see ui/Emblem.svelte).
 *
 * Every motif is a seamless tile whose most telling part sits at its centre,
 * because the small square emblem shows little more than one tile.
 */
export const MOTIFS = ['kawung', 'parang', 'ceplok', 'truntum', 'nitik', 'gringsing'] as const
export type Motif = (typeof MOTIFS)[number]

/** Which of the emblem's inks fills a shape. */
export type Ink = 'ground' | 'figure' | 'detail'
export interface Shape {
  ink: Ink
  d: string
}

export interface EmblemSpec {
  motif: Motif
  /** 0..3: how ground, figure and detail are inked. */
  scheme: number
  /** 0 or 1: a variation in the carving. */
  cut: number
  /** Mirrors the diagonal motifs. */
  flip: boolean
}

export interface Tile {
  width: number
  height: number
  rotate: number
  shapes: Shape[]
  /** Units visible across the small square emblem. */
  span: number
}

/** FNV-1a with a final mix, so ids that differ in one character land far apart. */
function hash(text: string): number {
  let h = 0x811c9dc5
  for (let i = 0; i < text.length; i++) h = Math.imul(h ^ text.charCodeAt(i), 0x01000193)
  h = Math.imul(h ^ (h >>> 15), 0x2c1b3c6d)
  h = Math.imul(h ^ (h >>> 12), 0x297a2d39)
  return (h ^ (h >>> 15)) >>> 0
}

export function emblemSpec(id: string): EmblemSpec {
  const h = hash(id)
  return {
    motif: MOTIFS[h % 6]!,
    scheme: (h >>> 8) % 4,
    cut: (h >>> 16) % 2,
    flip: (h >>> 20) % 2 === 1,
  }
}

const n = (v: number) => String(Math.round(v * 100) / 100)
const dot = (x: number, y: number, r: number) =>
  `M${n(x - r)} ${n(y)}a${n(r)} ${n(r)} 0 1 0 ${n(2 * r)} 0a${n(r)} ${n(r)} 0 1 0 ${n(-2 * r)} 0z`
const diamond = (x: number, y: number, rx: number, ry = rx) =>
  `M${n(x)} ${n(y - ry)}L${n(x + rx)} ${n(y)}L${n(x)} ${n(y + ry)}L${n(x - rx)} ${n(y)}z`

/** A leaf from distance `from` to `to` around (x, y), pointing at `angle` degrees; `belly` shifts its widest point. */
function leaf(x: number, y: number, angle: number, from: number, to: number, width: number, belly = 0.5): string {
  const a = (angle * Math.PI) / 180
  const point = (along: number, side: number) =>
    `${n(x + Math.cos(a) * along - Math.sin(a) * side)} ${n(y + Math.sin(a) * along + Math.cos(a) * side)}`
  const len = to - from
  const near = from + len * belly * 0.42
  const far = from + len * (1 - (1 - belly) * 0.42)
  const w = width * 0.667
  return `M${point(from, 0)}C${point(near, w)} ${point(far, w)} ${point(to, 0)}C${point(far, -w)} ${point(near, -w)} ${point(from, 0)}z`
}

const around = (count: number, start: number, draw: (angle: number) => string) =>
  Array.from({ length: count }, (_, i) => draw(start + (i * 360) / count)).join('')

/** Repeats a drawing on the tile's edges, for parts that cross them. */
const wrap = (xs: number[], ys: number[], draw: (x: number, y: number) => string) =>
  xs.flatMap((x) => ys.map((y) => draw(x, y))).join('')

export function emblemTile({ motif, cut, flip }: EmblemSpec): Tile {
  switch (motif) {
    // Sugar palm fruit cut open: four plump ovals meeting at a point, each with its seeds.
    case 'kawung': {
      const petals = (draw: (x: number, y: number, angle: number) => string) =>
        wrap([0, 40], [20], (x, y) => draw(x, y, 0)) + wrap([20], [0, 40], (x, y) => draw(x, y, 90))
      return {
        width: 40,
        height: 40,
        rotate: 45,
        span: 46,
        shapes: [
          { ink: 'figure', d: petals((x, y, a) => leaf(x, y, a, -18.4, 18.4, 17)) },
          {
            ink: 'ground',
            d: cut
              ? petals((x, y, a) => leaf(x, y, a, -11, 11, 5.4))
              : petals((x, y, a) => leaf(x, y, a, -12, -1.6, 4.6) + leaf(x, y, a, 1.6, 12, 4.6)),
          },
          {
            ink: 'detail',
            d: wrap([0, 40], [0, 40], (x, y) => (cut ? diamond(x, y, 6) : around(4, 0, (a) => leaf(x, y, a, 1.4, 7.4, 3.4)))),
          },
          { ink: 'detail', d: dot(20, 20, 1.9) },
        ],
      }
    }

    // The broken blade: a slanting row of S-curves between strings of lozenges.
    case 'parang': {
      const blade = (x: number) =>
        `M${n(x + 1)} 5C${n(x + 9)} 5 ${n(x + 15)} 9 ${n(x + 14.4)} 15.5C${n(x + 14)} 20 ${n(x + 9.6)} 21.4 ${n(x + 10)} 26C${n(x + 10.4)} 30 ${n(x + 14)} 32.4 ${n(x + 18)} 33C${n(x + 9)} 34.4 ${n(x + 1.6)} 31 ${n(x + 2)} 24.4C${n(x + 2.3)} 19.4 ${n(x + 7)} 17.6 ${n(x + 6.6)} 12.6C${n(x + 6.3)} 9 ${n(x + 4)} 6.4 ${n(x + 1)} 5z`
      return {
        width: 16,
        height: 44,
        rotate: flip ? 45 : -45,
        span: 50,
        shapes: [
          { ink: 'figure', d: [-16, 0, 16].map(blade).join('') },
          { ink: 'detail', d: wrap([-3.4, 12.6], [19], (x, y) => dot(x + 6, y - 6.4, 1.7)) },
          { ink: 'figure', d: 'M0 1.2h16v1.4H0zM0 35.6h16v1.4H0z' },
          { ink: 'detail', d: cut ? diamond(8, 40.1, 6.4, 2.2) : diamond(4, 40.1, 2.8, 2.3) + diamond(12, 40.1, 2.8, 2.3) },
        ],
      }
    }

    // A rosette in every square, tied to its neighbours at the corners.
    case 'ceplok':
      return {
        width: 48,
        height: 48,
        rotate: 0,
        span: 48,
        shapes: [
          { ink: 'figure', d: around(4, 45, (a) => leaf(24, 24, a, 6, 26, 12.5, 0.45)) },
          { ink: 'ground', d: around(4, 45, (a) => leaf(24, 24, a, 10, 20, 4)) },
          { ink: 'detail', d: around(4, 0, (a) => leaf(24, 24, a, 7, cut ? 19 : 21, cut ? 8 : 5, 0.6)) },
          { ink: 'figure', d: dot(24, 24, 5) },
          { ink: 'ground', d: dot(24, 24, 2.2) },
          {
            ink: 'figure',
            d: cut
              ? wrap([0, 48], [24], (x, y) => diamond(x, y, 3.4)) + wrap([24], [0, 48], (x, y) => diamond(x, y, 3.4))
              : wrap([0, 48], [24], (x, y) => dot(x, y, 2.4)) + wrap([24], [0, 48], (x, y) => dot(x, y, 2.4)),
          },
          { ink: 'detail', d: wrap([0, 48], [0, 48], (x, y) => dot(x, y, 2.6)) },
        ],
      }

    // Stars scattered over the night sky, the pattern a queen drew while she waited.
    case 'truntum': {
      const star = (x: number, y: number, r: number) =>
        around(8, 0, (a) => leaf(x, y, a, r * 0.24, r * (a % 90 ? 0.8 : 1), r * 0.36, 0.62))
      const lace = (x: number, y: number) => around(cut ? 4 : 8, 45, (a) => {
        const rad = (a * Math.PI) / 180
        return dot(x + Math.cos(rad) * 13.6, y + Math.sin(rad) * 13.6, 0.95)
      })
      return {
        width: 40,
        height: 40,
        rotate: 0,
        span: 29,
        shapes: [
          { ink: 'figure', d: star(20, 20, 12) + wrap([0, 40], [0, 40], (x, y) => star(x, y, 12)) },
          { ink: 'detail', d: dot(20, 20, 2.1) + wrap([0, 40], [0, 40], (x, y) => dot(x, y, 2.1)) },
          { ink: 'detail', d: wrap([0, 20, 40], [0, 20, 40], (x, y) => ((x + y) % 40 ? dot(x, y, 1.3) : '')) + lace(20, 20) },
        ],
      }
    }

    // Drawn with a square-cut pen, to look like woven cloth: everything is small squares.
    case 'nitik': {
      // One quarter; the other three mirror it. The tile's centre is bottom right.
      const quarter = cut
        ? ['o.#...', '.#...#', '#...#.', '...#.#', '..#.#o', '.#.#oo']
        : ['##...#', '#...#.', '...#.#', '..#.o.', '.#.o.#', '#.#.##']
      const half = quarter.map((row) => row + [...row].reverse().join(''))
      const rows = [...half, ...half.toReversed()]
      const cells = (mark: string) =>
        rows.flatMap((row, y) => [...row].map((c, x) => (c === mark ? `M${x * 4 + 0.3} ${y * 4 + 0.3}h3.4v3.4h-3.4z` : ''))).join('')
      return {
        width: 48,
        height: 48,
        rotate: 0,
        span: 44,
        shapes: [
          { ink: 'figure', d: cells('#') },
          { ink: 'detail', d: cells('o') },
        ],
      }
    }

    // Dragon scales, one of the oldest patterns: overlapping rounds, each with an eye.
    case 'gringsing': {
      const shapes: Shape[] = []
      // Lower rows cover upper ones, so rows are painted top to bottom, beyond both edges.
      for (let row = -1; row <= 2; row++) {
        const y = row * 14
        const xs = row % 2 ? [-14, 14, 42] : [0, 28]
        const rounds = (r: number) => xs.map((x) => dot(x, y, r)).join('')
        shapes.push(
          { ink: 'ground', d: rounds(15.4) },
          { ink: 'figure', d: rounds(13.8) },
          { ink: 'ground', d: rounds(cut ? 10.6 : 11.6) },
        )
        if (!cut) shapes.push({ ink: 'figure', d: rounds(9.2) }, { ink: 'ground', d: rounds(6.8) })
        shapes.push({ ink: 'detail', d: xs.map((x) => dot(x, y - (cut ? 1.5 : -2), cut ? 3.8 : 2.8)).join('') })
      }
      return { width: 28, height: 28, rotate: 0, span: 42, shapes }
    }
  }
}
