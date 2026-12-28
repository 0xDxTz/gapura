import { expect, test } from 'vitest'
import { emblemSpec, emblemTile, MOTIFS } from '$lib/emblem'

test('an id always gives the same emblem', () => {
  expect(emblemSpec('k3v9q2')).toEqual(emblemSpec('k3v9q2'))
  // Changing the hash would change the emblem of every server people have learned to recognise.
  expect(emblemSpec('survival')).toMatchInlineSnapshot(`
    {
      "cut": 0,
      "flip": true,
      "motif": "ceplok",
      "scheme": 2,
    }
  `)
})

test('neighbouring ids spread over all motifs', () => {
  const seen = new Map<string, number>()
  for (let i = 0; i < 600; i++) {
    const { motif } = emblemSpec(`server-${i}`)
    seen.set(motif, (seen.get(motif) ?? 0) + 1)
  }
  expect([...seen.keys()].sort()).toEqual([...MOTIFS].sort())
  for (const n of seen.values()) expect(n).toBeGreaterThan(60)
})

test('every motif draws valid paths', () => {
  for (const motif of MOTIFS) {
    for (const cut of [0, 1]) {
      const tile = emblemTile({ motif, cut, scheme: 0, flip: false })
      for (const shape of tile.shapes) expect(shape.d).toMatch(/^M[\d\s.,MLHVCAaZzhvlc-]+$/)
    }
  }
})
