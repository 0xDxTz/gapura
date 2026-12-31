import { expect, test } from 'vitest'
import type { Invite } from '$lib/api'
import { causeBefore, causeOf } from '$lib/console/causes'
import { addresses, bedrockVersion, checks, guideFor, troubleOf, type Facts } from '$lib/server/joining'

const ports = [{ name: 'game', protocol: 'both', port: 19132 }]
const at = (more: Partial<Invite>) => addresses({ address: '203.0.113.24:19132', way: 'router', ports, ...more })

test('people at home and people elsewhere get different addresses', () => {
  expect(at({ local_ip: '192.168.1.20' })).toEqual({ home: '192.168.1.20:19132', away: '203.0.113.24:19132' })
  // An address of the home network is never offered to somebody elsewhere.
  expect(at({ way: 'local', address: '192.168.1.20:19132', local_ip: '192.168.1.20' })).toEqual({ home: '192.168.1.20:19132' })
  // Only admins learn the address inside, and on a rented machine there is no home.
  expect(at({})).toEqual({ away: '203.0.113.24:19132' })
  expect(at({ way: 'direct', local_ip: '203.0.113.24' })).toEqual({ away: '203.0.113.24:19132' })
  // The relay gives out ports of its own; at home the server still has its own.
  expect(at({ way: 'relay', address: 'vps.example.com:30001', local_ip: '10.0.0.4' }).home).toBe('10.0.0.4:19132')
  // A game that cannot use one has no address elsewhere, so there is nothing to send.
  expect(at({ way: 'relay', problem: 'relay_game', address: 'vps.example.com:30001', local_ip: '10.0.0.4' })).toEqual({ home: '10.0.0.4:19132' })
  expect(at({ way: 'relay', problem: 'relay_game', address: 'vps.example.com:30001' })).toEqual({})
})

test('every game leads to a guide', () => {
  expect(guideFor('Minecraft: Bedrock Edition')).toMatchObject({ id: 'bedrock', apart: true })
  expect(guideFor('Minecraft: Java Edition').id).toBe('java')
  expect(guideFor('Terraria').id).toBe('terraria')
  expect(guideFor('My own game').id).toBe('other')
})

test('the version of Bedrock comes from its last start', () => {
  const lines = ['Version: 1.26.70.2', 'Starting Bedrock.', '[2026-12-31 13:32:28:431 INFO] Version: 1.26.71.1', 'Session ID: b7fed77b'].map((text) => ({ text }))
  expect(bedrockVersion(lines)).toBe('1.26.71.1')
  expect(bedrockVersion([])).toBe('')
})

test('the checklist begins with what is known to be wrong', () => {
  const facts: Facts = { place: 'home', guide: guideFor('Minecraft: Bedrock Edition'), port: 25565, up: true, answers: false, players: { online: 10, max: 10 }, invitedOnly: true }
  const ids = (more: Partial<Facts>) => checks({ ...facts, ...more }).map((c) => `${c.id} ${c.state}`)
  expect(ids({})).toEqual([
    'answers bad', 'full bad', 'invited look', 'wifi look', 'version look', 'edition look', 'port look', 'account look', 'firewall look', 'up ok',
  ])
  // Whether a stopped server answers is no question.
  expect(ids({ up: false, invitedOnly: false, port: 19132, place: 'away' })).toEqual(['up bad', 'version look', 'edition look', 'account look'])
  expect(ids({ guide: guideFor('Valheim'), answers: undefined, players: undefined, invitedOnly: false, place: 'away' })).toEqual(['version look', 'up ok'])
})

test('what keeps friends elsewhere out of Bedrock is on their list only', () => {
  expect(troubleOf({ problem: 'public_ip_changed', steps: ['public_ip'] })).toBe('public_ip_changed')
  expect(troubleOf({ problem: 'closed', steps: ['firewall', 'public_ip'] })).toBe('public_ip')
  expect(troubleOf({ problem: 'relay_game', steps: ['relay_leave'] })).toBe('relay_game')
  expect(troubleOf({ problem: 'lan', steps: ['open_ports'] })).toBeUndefined()
  const facts: Facts = { place: 'away', guide: guideFor('Minecraft: Bedrock Edition'), port: 19132, up: true, answers: true, invitedOnly: false, trouble: 'public_ip' }
  expect(checks(facts)[0]).toEqual({ id: 'public_ip', state: 'bad' })
  expect(checks({ ...facts, place: 'home' }).map((c) => c.id)).not.toContain('public_ip')
})

test('the last words of a server tell why it ended', () => {
  const said = (...texts: string[]) => causeOf(texts.map((text) => ({ run: 2, stream: 'out', text })))
  expect(said('Invalid maximum heap size: -Xmx-26M', 'Error: Could not create the Java Virtual Machine.')).toBe('memory')
  expect(said('[13:00:00 WARN]: **** FAILED TO BIND TO PORT!')).toBe('port')
  expect(said('java.net.BindException: Address already in use')).toBe('port')
  expect(said('Error: LinkageError java.lang.UnsupportedClassVersionError: net/minecraft/bundler/Main')).toBe('java')
  expect(said('[Server thread/INFO]: You need to agree to the EULA in order to run the server.')).toBe('eula')
  expect(said('java.io.IOException: No space left on device', 'java.lang.OutOfMemoryError')).toBe('disk')
  expect(said('Something else')).toBeNull()
  expect(causeOf([])).toBeNull()
  // Neither the chat, nor a command, nor an earlier run is a reason.
  expect(said('<Budi> my phone is out of memory')).toBeNull()
  expect(causeOf([{ run: 1, stream: 'err', text: 'Address already in use' }, { run: 2, stream: 'in', text: 'say out of memory' }])).toBeNull()
})

test('the reason stays while the server tries again by itself, not after somebody started it', () => {
  const line = (run: number, text: string, stream = 'sys') => ({ run, stream, text })
  const failed = [line(1, 'FAILED TO BIND TO PORT', 'out'), line(1, 'The server ended before it was ready (exit code 1).'), line(1, 'Restarting in 10s (attempt 2 of 4).')]
  expect(causeBefore([...failed, line(1, 'Starting Paper.'), line(2, 'Loading libraries', 'out')])).toBe('port')
  expect(causeBefore([...failed, line(1, 'The restart was cancelled.'), line(1, 'Starting Paper.'), line(2, 'Loading', 'out')])).toBeNull()
  expect(causeBefore([...failed, line(2, 'Stopped.'), line(3, 'Loading', 'out')])).toBeNull()
  expect(causeBefore([line(1, 'Loading', 'out')])).toBeNull()
})
