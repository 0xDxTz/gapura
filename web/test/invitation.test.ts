import { expect, test } from 'vitest'
import { invitation } from '$lib/server/invitation'
import { parts } from '$lib/server/joining'

test('an invitation says what to type, in both languages', () => {
  const java = { address: '203.0.113.24:25565', game: 'Minecraft: Java Edition', version: '1.21.8' }
  expect(invitation('en', 'Survival', java)).toBe(
    'Come and play on my server “Survival”.\n\nGame: Minecraft: Java Edition, version 1.21.8\nAddress: 203.0.113.24:25565\n\nIn Minecraft: Multiplayer, Add Server.',
  )
  expect(invitation('id', 'Survival', java)).toBe(
    'Ayo main di serverku, “Survival”.\n\nGame: Minecraft: Java Edition, versi 1.21.8\nAlamat: 203.0.113.24:25565\n\nDi Minecraft: Multiplayer, Add Server.',
  )
  expect(invitation('en', 'S', { ...java, version: '' })).toContain('Game: Minecraft: Java Edition\n')
})

test('Bedrock asks for address and port in two fields', () => {
  const text = invitation('en', 'Pocket', { address: '[2001:db8::1]:19132', game: 'Minecraft: Bedrock Edition', version: '' })
  expect(text).toMatch(/Address: 2001:db8::1\nPort: 19132\n\nIn Minecraft: Play, Servers, Add Server\.$/)
  expect(parts('play.example.com:25565')).toEqual({ host: 'play.example.com', port: '25565' })
})

test('an address that only works at home says so', () => {
  const invite = { address: '192.168.1.20:2456', game: 'Mumble', version: '' }
  expect(invitation('en', 'S', invite, 'home')).toMatch(/Address: 192\.168\.1\.20:2456\n\nThis only works on the same Wi-Fi as the server\.$/)
  expect(invitation('id', 'S', { ...invite, game: 'Valheim' }, 'home')).toMatch(/Add server\.\nHanya bisa dari Wi-Fi yang sama dengan server\.$/)
  expect(invitation('en', 'S', invite)).not.toContain('Wi-Fi')
})

test('the message asks for the name when only listed players get in, and warns of a sleeping server', () => {
  const java = { address: '203.0.113.24:25565', game: 'Minecraft: Java Edition', version: '' }
  expect(invitation('en', 'S', java, 'away', { listed: true })).toMatch(/Add Server\.\nSend me your Minecraft name so that I can add you\.$/)
  expect(invitation('id', 'S', java, 'away', { listed: true, sleeps: true })).toMatch(/Add Server\.\nKirim nama Minecraft-mu, biar aku tambahkan dulu\.\nServernya tidur kalau/)
  expect(invitation('en', 'S', java, 'home', { sleeps: true })).toMatch(/same Wi-Fi as the server\.\nThe server sleeps while nobody plays\. .*try again after a moment\.$/)
  // Without a hint for the game there is still an empty line before.
  expect(invitation('en', 'S', { ...java, game: 'Another' }, 'away', { sleeps: true })).toContain('25565\n\nThe server sleeps')
  expect(invitation('en', 'S', java, 'away', {})).toBe(invitation('en', 'S', java))
})

test('the address of a tunnel is sent as it was entered, port and all', () => {
  const tunnel = { address: 'abc.joinmc.link:41234', game: 'Minecraft: Java Edition', version: '' }
  expect(invitation('en', 'S', tunnel)).toContain('\nAddress: abc.joinmc.link:41234\n')
})
