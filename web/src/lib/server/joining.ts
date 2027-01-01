import type { Invite } from '$lib/api'

/** Splits "host:port" and "[v6]:port". */
export function parts(address: string): { host: string; port: string } {
  const at = address.lastIndexOf(':')
  return { host: address.slice(0, at).replace(/^\[(.*)\]$/, '$1'), port: address.slice(at + 1) }
}

export type GuideId = 'bedrock' | 'java' | 'valheim' | 'terraria' | 'factorio' | 'palworld' | 'rust' | 'other'

/** How players get into a game. The words are `join.<id>.<step>`. */
export interface Guide {
  id: GuideId
  steps: number
  /** The game asks for address and port in two fields. */
  apart?: boolean
  /** The port that the game assumes. */
  usual?: number
}

const GUIDES: (Guide & { game: RegExp })[] = [
  { game: /bedrock/i, id: 'bedrock', steps: 4, apart: true, usual: 19132 },
  { game: /minecraft/i, id: 'java', steps: 3, usual: 25565 },
  { game: /^valheim$/i, id: 'valheim', steps: 3 },
  { game: /^terraria$/i, id: 'terraria', steps: 3, apart: true, usual: 7777 },
  { game: /^factorio$/i, id: 'factorio', steps: 2 },
  { game: /^palworld$/i, id: 'palworld', steps: 2 },
  { game: /^rust$/i, id: 'rust', steps: 2 },
]

export function guideFor(game: string): Guide {
  return GUIDES.find((g) => g.game.test(game)) ?? { id: 'other', steps: 2 }
}

/** An address that only means something inside one home or office. */
export const isPrivate = (host: string): boolean =>
  /^(10\.|127\.|192\.168\.|169\.254\.|172\.(1[6-9]|2\d|3[01])\.|f[cd][0-9a-f]{2}:|fe80:)/i.test(host)

/**
 * Somebody entered a name without a port, and gets the one of the server with it. A tunnel for Java Edition may mean
 * 25565 instead, or the SRV record that the game only looks for with that port. Nobody here can tell, so people are told.
 */
export function portIsGuess(guide: Guide, entered: string, port: number): boolean {
  return guide.id === 'java' && !!entered.trim() && port !== guide.usual && !/:\d*$/.test(entered.trim().replace(/^\[.*\]/, ''))
}

/**
 * What to say about the relay, whenever the server is published through one: players use it, or it is only open as
 * well. Nothing when that step of the list says it already, with the same button.
 */
export function relayNote(invite: Pick<Invite, 'relay' | 'way' | 'steps'>, stepsShown: boolean): 'used' | 'also' | null {
  if (!invite.relay || (stepsShown && invite.steps.includes('relay_leave'))) return null
  return invite.way === 'relay' ? 'used' : 'also'
}

export type Place = 'home' | 'away'

/** Leads to that field of the settings, next to the variables of the game: ?variable=public_address. */
export const PUBLIC_ADDRESS = 'public_address'

/** What people type, by where they are. Missing: nothing would work there, or it is not known. */
export function addresses(invite: Pick<Invite, 'address' | 'way' | 'local_ip' | 'home' | 'ports' | 'problem'>): Partial<Record<Place, string>> {
  if (invite.way === 'local') return { home: invite.address }
  // The address of a relay leads nowhere for a game that cannot use one.
  const away = invite.problem === 'relay_game' ? {} : { away: invite.address }
  // Next to an address of its own, the one that everybody at home had before.
  if (invite.home) return { home: invite.home, ...away }
  const port = invite.ports[0]?.port
  if (!invite.local_ip || !isPrivate(invite.local_ip) || !port) return away
  return { home: `${invite.local_ip}:${port}`, ...away }
}

/**
 * Bedrock no longer tells its version to whoever asks, but writes it down when it starts. Phones update by
 * themselves, so that is the first thing to compare.
 */
export function bedrockVersion(lines: readonly { text: string }[]): string {
  for (let i = lines.length - 1; i >= 0; i--) {
    const found = /\bVersion:? (\d+(?:\.\d+){2,3})\b/.exec(lines[i]!.text)
    if (found) return found[1]!
  }
  return ''
}

/** What keeps friends elsewhere out although the port may be open. The panel decides, see api.Invite. */
export type Trouble = 'public_ip' | 'public_ip_changed' | 'relay_game' | 'custom_game'

export function troubleOf(invite: Pick<Invite, 'problem' | 'steps'>): Trouble | undefined {
  if (invite.problem === 'relay_game' || invite.problem === 'public_ip_changed' || invite.problem === 'custom_game') return invite.problem
  return invite.steps.includes('public_ip') ? 'public_ip' : undefined
}

/**
 * What to type in the console of Minecraft to let somebody in, or '' when that cannot be a name. Names of Java Edition
 * are strict; gamertags may have spaces and need quotes then.
 */
export function addToList(guide: GuideId, name: string): string {
  const who = name.trim()
  if (guide === 'java') return /^\w{1,16}$/.test(who) ? `whitelist add ${who}` : ''
  if (guide === 'bedrock') return /^[\p{L}\p{M}\p{N}_# ]{1,32}$/u.test(who) ? `allowlist add ${who.includes(' ') ? `"${who}"` : who}` : ''
  return ''
}

export type CheckId = Trouble | 'up' | 'answers' | 'full' | 'invited' | 'version' | 'edition' | 'port' | 'wifi' | 'account' | 'firewall'
/** ok and bad: the panel knows. look: only a person can tell. */
export type Check = { id: CheckId; state: 'ok' | 'bad' | 'look' }

export interface Facts {
  place: Place
  guide: Guide
  port: number
  up: boolean
  /** The game said how many play. Undefined: it was not asked, or not long enough ago. */
  answers?: boolean
  players?: { online: number; max: number }
  /** Only listed players may join. */
  invitedOnly: boolean
  trouble?: Trouble
}

/** What to go through when somebody cannot join: known trouble first, then what only people can see. */
export function checks(f: Facts): Check[] {
  const minecraft = f.guide.id === 'bedrock' || f.guide.id === 'java'
  const list: (Check | false)[] = [
    { id: 'up', state: f.up ? 'ok' : 'bad' },
    f.up && f.answers !== undefined && { id: 'answers', state: f.answers ? 'ok' : 'bad' },
    f.place === 'away' && !!f.trouble && { id: f.trouble, state: 'bad' },
    f.up && !!f.players?.max && f.players.online >= f.players.max && { id: 'full', state: 'bad' },
    f.invitedOnly && { id: 'invited', state: 'look' },
    f.place === 'home' && { id: 'wifi', state: 'look' },
    { id: 'version', state: 'look' },
    minecraft && { id: 'edition', state: 'look' },
    !!f.guide.usual && f.guide.usual !== f.port && { id: 'port', state: 'look' },
    f.guide.id === 'bedrock' && { id: 'account', state: 'look' },
    f.place === 'home' && { id: 'firewall', state: 'look' },
  ]
  const order = { bad: 0, look: 1, ok: 2 }
  return list.filter((c) => !!c).sort((a, b) => order[a.state] - order[b.state])
}
