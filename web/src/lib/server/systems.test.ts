import { expect, test } from 'vitest'
import { fits, fitsSome, systemNames } from './systems'

test('a game is only offered where a node can run it', () => {
  const windows = { system: 'windows' }
  const linux = { system: 'linux' }
  expect(fits(['linux'], windows)).toBe(false)
  expect(fits(['linux', 'windows'], windows)).toBe(true)
  expect(fitsSome(['linux'], [windows])).toBe(false)
  expect(fitsSome(['linux'], [windows, linux])).toBe(true)
  expect(fitsSome(['linux'], [])).toBe(true) // the first node may still be anything
})

test('systems have the names people know', () => {
  expect(systemNames(['linux', 'macos', 'windows'])).toBe('Linux, macOS, Windows')
  expect(systemNames(['plan9'])).toBe('plan9')
})
