/** The drawing of the gate, in units of its own: GateWalls.svelte shows it, and the landing page in its own light. */

// Each tier: how far it reaches from the opening, and how tall it is. A cornice
// slightly wider than the wall below it closes every tier, as in carved stone.
const TIERS: [reach: number, height: number][] = [
  [30, 50], [60, 56], [96, 66], [140, 80], [192, 96], [250, 114], [316, 140], [392, 214],
]
export const HEIGHT = 900
export const WIDTH = 420

/** Outline and carved lines of the right half, opening on the left at x = 0. */
export const { outline, courses } = (() => {
  let y = HEIGHT - TIERS.reduce((sum, [, height]) => sum + height, 0)
  let path = `M0 ${y - 46}C2 ${y - 26} 14 ${y - 22} 14 ${y - 8}V${y}`
  const lines: string[] = []
  for (const [reach, height] of TIERS) {
    const lip = 9
    path += `H${reach}V${y + 7}H${reach + lip}V${y + 19}H${reach}V${y + height}`
    lines.push(`M0 ${y + 7}H${reach + lip}M0 ${y + 19}H${reach + lip}`)
    if (height > 80) lines.push(`M0 ${y + 27}H${reach}M26 ${y + height - 14}V${y + 41}H${reach - 22}V${y + height - 14}z`)
    y += height
  }
  return { outline: `${path}H0z`, courses: lines.join('') }
})()
