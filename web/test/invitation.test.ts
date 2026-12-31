import { expect, test } from 'vitest'
import { invitation, parts } from '$lib/server/invitation'

test('an invitation says what to type, in both languages', () => {
  const java = { address: '203.0.113.24:25565', game: 'Minecraft: Java Edition', version: '1.21.8' }
  expect(invitation('en', 'Survival', java)).toBe(
    'Come and play on my server “Survival”.\n\nGame: Minecraft: Java Edition, version 1.21.8\nAddress: 203.0.113.24:25565',
  )
  expect(invitation('id', 'Survival', java)).toBe(
    'Ayo main di server saya “Survival”.\n\nGame: Minecraft: Java Edition, versi 1.21.8\nAlamat: 203.0.113.24:25565',
  )
  expect(invitation('en', 'S', { ...java, version: '' })).toContain('Game: Minecraft: Java Edition\n')
})

test('Bedrock asks for address and port in two fields', () => {
  const text = invitation('en', 'Pocket', { address: '[2001:db8::1]:19132', game: 'Minecraft: Bedrock Edition', version: '' })
  expect(text).toMatch(/Address: 2001:db8::1\nPort: 19132$/)
  expect(parts('play.example.com:25565')).toEqual({ host: 'play.example.com', port: '25565' })
})
