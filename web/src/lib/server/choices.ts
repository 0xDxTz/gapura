import type { Variable } from '$lib/api'

/** What a game cannot decide for people who only want to play together, the most asked for first. */
const PLAIN = ['GAMEMODE', 'GAME_MODE', 'DIFFICULTY', 'PRESET', 'WORLD_DIFFICULTY', 'MAX_PLAYERS', 'MAX_USERS', 'SERVER_PASSWORD', 'GAME_PASSWORD']
const SHOWN = 3

/** Has to be filled in: nothing sensible can be assumed, as for a password. */
export const blank = (v: Variable): boolean => !!v.required && !v.default

/**
 * The few settings of a new server that are worth a question, and the rest, which is right as it is: versions,
 * seeds, names of folders. Everything can be changed later.
 */
export function choices(settings: readonly Variable[]): { first: Variable[]; rest: Variable[] } {
  const must = settings.filter(blank)
  const plain = PLAIN.flatMap((key) => settings.filter((v) => v.key === key && !must.includes(v)))
  const first = [...must, ...plain.slice(0, Math.max(0, SHOWN - must.length))]
  const rest = settings.filter((v) => !first.includes(v))
  // Folding away a single one hides more than it saves.
  return rest.length < 2 ? { first: [...first, ...rest], rest: [] } : { first, rest }
}
