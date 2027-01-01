import type { Invite } from '$lib/api'
import { guideFor, parts, type GuideId, type Place } from './joining'

/** The languages an invitation can be written in: those of the reader's friends, not of the page. */
export const TONGUES = [
  { value: 'en', label: 'English' },
  { value: 'id', label: 'Bahasa Indonesia' },
] as const
export type Tongue = (typeof TONGUES)[number]['value']

/** Where in the game the address goes, for those that most people never searched for it. Names of buttons are the game's. */
const WHERE: Record<Tongue, Partial<Record<GuideId, string>>> = {
  en: {
    bedrock: 'In Minecraft: Play, Servers, Add Server.',
    java: 'In Minecraft: Multiplayer, Add Server.',
    valheim: 'In Valheim: Join Game, Add server.',
    terraria: 'In Terraria: Multiplayer, Join via IP.',
    factorio: 'In Factorio: Multiplayer, Connect to address.',
    palworld: 'In Palworld: Join Multiplayer Game, then the field at the bottom.',
  },
  id: {
    bedrock: 'Di Minecraft: Play, Servers, Add Server.',
    java: 'Di Minecraft: Multiplayer, Add Server.',
    valheim: 'Di Valheim: Join Game, Add server.',
    terraria: 'Di Terraria: Multiplayer, Join via IP.',
    factorio: 'Di Factorio: Multiplayer, Connect to address.',
    palworld: 'Di Palworld: Join Multiplayer Game, lalu kolom di bagian bawah.',
  },
}

const WORDS = {
  en: { hello: (name: string) => `Come and play on my server “${name}”.`, game: 'Game', version: 'version', address: 'Address', port: 'Port', home: 'This only works on the same Wi-Fi as the server.',
    listed: 'Send me your Minecraft name so that I can add you.', sleeps: 'The server sleeps while nobody plays. The first try may fail while it wakes up, so try again after a moment.' },
  id: { hello: (name: string) => `Ayo main di serverku, “${name}”.`, game: 'Game', version: 'versi', address: 'Alamat', port: 'Port', home: 'Hanya bisa dari Wi-Fi yang sama dengan server.',
    listed: 'Kirim nama Minecraft-mu, biar aku tambahkan dulu.', sleeps: 'Servernya tidur kalau tidak ada yang main. Percobaan pertama mungkin gagal karena server baru bangun, jadi coba lagi sebentar kemudian.' },
} as const

export interface Notes {
  /** Only listed players get in. */
  listed?: boolean
  /** It sleeps when nobody is on. */
  sleeps?: boolean
}

/** The message to paste into a chat. */
export function invitation(tongue: Tongue, name: string, invite: Pick<Invite, 'address' | 'game' | 'version'>, place: Place = 'away', { listed, sleeps }: Notes = {}): string {
  const w = WORDS[tongue]
  const guide = guideFor(invite.game)
  const lines = [w.hello(name), '', `${w.game}: ${invite.game}${invite.version ? `, ${w.version} ${invite.version}` : ''}`]
  if (guide.apart) {
    const { host, port } = parts(invite.address)
    lines.push(`${w.address}: ${host}`, `${w.port}: ${port}`)
  } else lines.push(`${w.address}: ${invite.address}`)
  const where = WHERE[tongue][guide.id]
  if (where) lines.push('', where)
  const notes = [place === 'home' && w.home, listed && w.listed, sleeps && w.sleeps].filter((note) => note !== false && note !== undefined)
  if (notes.length) lines.push(...(where ? [] : ['']), ...notes)
  return lines.join('\n')
}
