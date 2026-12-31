import type { Invite } from '$lib/api'

/** The languages an invitation can be written in: those of the reader's friends, not of the page. */
export const TONGUES = [
  { value: 'en', label: 'English' },
  { value: 'id', label: 'Bahasa Indonesia' },
] as const
export type Tongue = (typeof TONGUES)[number]['value']

const WORDS = {
  en: { hello: (name: string) => `Come and play on my server “${name}”.`, game: 'Game', version: 'version', address: 'Address', port: 'Port' },
  id: { hello: (name: string) => `Ayo main di server saya “${name}”.`, game: 'Game', version: 'versi', address: 'Alamat', port: 'Port' },
} as const

/** Bedrock asks for the port in a field of its own. */
const separate = (game: string) => /bedrock/i.test(game)

/** Splits "host:port" and "[v6]:port". */
export function parts(address: string): { host: string; port: string } {
  const at = address.lastIndexOf(':')
  return { host: address.slice(0, at).replace(/^\[(.*)\]$/, '$1'), port: address.slice(at + 1) }
}

/** The message to paste into a chat. */
export function invitation(tongue: Tongue, name: string, invite: Pick<Invite, 'address' | 'game' | 'version'>): string {
  const w = WORDS[tongue]
  const lines = [w.hello(name), '', `${w.game}: ${invite.game}${invite.version ? `, ${w.version} ${invite.version}` : ''}`]
  if (separate(invite.game)) {
    const { host, port } = parts(invite.address)
    lines.push(`${w.address}: ${host}`, `${w.port}: ${port}`)
  } else lines.push(`${w.address}: ${invite.address}`)
  return lines.join('\n')
}
