import type { ConsoleLine } from '$lib/api'

/** Why a server ended, as far as its last words tell. The text is `notice.cause.<id>`. */
export type Cause = 'port' | 'memory' | 'java' | 'eula' | 'disk'

// The most telling first: a full disk makes Java complain about other things, too.
const SIGNS: [Cause, RegExp][] = [
  ['disk', /No space left on device|Disk quota exceeded|not enough space on the disk/i],
  ['eula', /agree to the EULA/i],
  ['java', /UnsupportedClassVersionError|compiled by a more recent version of the Java|requires (running the server with )?Java \d+/i],
  ['port', /FAILED TO BIND TO PORT|Address already in use|address in use|IsPortInUse|Only one usage of each socket address|\bport \d+ is (already )?(in use|taken|used)/i],
  ['memory', /OutOfMemoryError|(Invalid|Too small) (maximum |initial )?heap|Could not reserve enough space|insufficient memory for the Java|Cannot allocate memory|\bout of memory\b|ran out of memory/i],
]

type Line = Pick<ConsoleLine, 'run' | 'stream' | 'text'>

/** Looks at the last run only: an old mistake that was corrected is no cause. */
export function causeOf(lines: readonly Line[]): Cause | null {
  const last = lines.at(-1)
  if (!last) return null
  // What people type is no sign, and neither is what players say in the chat.
  const words = lines.filter((l) => l.run === last.run && l.stream !== 'in' && !/<[^<>]{1,32}> /.test(l.text)).slice(-200)
  return SIGNS.find(([, sign]) => words.some((l) => sign.test(l.text)))?.[0] ?? null
}

/**
 * The same while the server starts again by itself, which for some games is most of the time. Somebody else's
 * start is a new attempt and may well work.
 */
export function causeBefore(lines: readonly Line[]): Cause | null {
  const at = lines.findLastIndex((l) => l.stream === 'sys' && l.text.startsWith('Restarting in '))
  if (at < 0) return null
  const since = lines.slice(at + 1).filter((l) => l.run !== lines[at]!.run)
  const noted = lines.slice(at + 1).filter((l) => l.run === lines[at]!.run)
  if (since.some((l) => l.run !== since[0]!.run) || noted.some((l) => !l.text.startsWith('Starting '))) return null
  return causeOf(lines.slice(0, at + 1))
}
