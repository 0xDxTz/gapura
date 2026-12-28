import { readFileSync } from 'node:fs'
import { describe, expect, test } from 'vitest'

const css = readFileSync(new URL('../src/styles/tokens.css', import.meta.url), 'utf8')
const tokens = Object.fromEntries(
  [...css.matchAll(/--([\w-]+): light-dark\((#\w{6}), (#\w{6})\)/g)].map((m) => [m[1]!, { light: m[2]!, dark: m[3]! }]),
)

function luminance(hex: string): number {
  const [r, g, b] = [1, 3, 5].map((i) => {
    const c = parseInt(hex.slice(i, i + 2), 16) / 255
    return c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4
  }) as [number, number, number]
  return 0.2126 * r + 0.7152 * g + 0.0722 * b
}
function contrast(a: string, b: string): number {
  const [high, low] = [luminance(a), luminance(b)].sort((x, y) => y - x) as [number, number]
  return (high + 0.05) / (low + 0.05)
}

describe.each(['light', 'dark'] as const)('%s theme', (theme) => {
  const colour = (name: string) => tokens[name]![theme]
  const text = ['ink', 'ink-2', 'ink-3', 'gold-ink', 'ok', 'warn', 'bad', 'idle']
  test.each(text)('%s is readable on every ground', (name) => {
    for (const ground of ['bg', 'surface', 'raised']) expect(contrast(colour(name), colour(ground))).toBeGreaterThanOrEqual(4.5)
  })
  test('console colours are readable on the console', () => {
    for (const name of Object.keys(tokens).filter((n) => n.startsWith('ansi-'))) {
      expect(contrast(colour(name), colour('surface')), name).toBeGreaterThanOrEqual(4.5)
    }
  })
  test('text on filled buttons', () => {
    for (const fill of ['gold', 'gold-hover']) expect(contrast('#1a1408', colour(fill))).toBeGreaterThanOrEqual(4.5)
    expect(contrast('#ffffff', colour('bad-fill'))).toBeGreaterThanOrEqual(4.5)
  })
  test('control borders can be seen on panels', () => {
    expect(contrast(colour('edge'), colour('surface'))).toBeGreaterThanOrEqual(3)
  })
})
