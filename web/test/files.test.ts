import { describe, expect, test } from 'vitest'
import type { FileEntry } from '$lib/api'
import { clean, crumbs, extractable, freeName, kindOf, parent, sorted, split, stepTowards, within } from '../src/pages/server/files/paths'
import { Selection } from '../src/pages/server/files/selection.svelte'

const entry = (name: string, more: Partial<FileEntry> = {}): FileEntry => ({
  name, path: `/${name}`, type: 'file', size: 0, mode: '0644', modified: '2026-01-01T00:00:00Z', editable: true, ...more,
})

describe('paths', () => {
  test('what someone types in the address stays inside the server', () => {
    expect(clean('../../etc//passwd/')).toBe('/etc/passwd')
    expect(clean('')).toBe('/')
  })
  test('within does not mistake a common beginning for a parent', () => {
    expect(within('/world_nether', '/world')).toBe(false)
    expect(within('/world/region', '/world')).toBe(true)
    expect(within('/world', '/')).toBe(true)
  })
  test('the way back from a folder', () => {
    expect(stepTowards('/plugins/Essentials/lang', '/')).toBe('/plugins')
    expect(stepTowards('/plugins/Essentials/lang', '/plugins')).toBe('/plugins/Essentials')
    expect(stepTowards('/plugins', '/world')).toBeNull()
    expect(stepTowards('/', '/')).toBeNull()
    expect(parent('/plugins')).toBe('/')
    expect(crumbs('/a/b')).toEqual([{ name: 'a', path: '/a' }, { name: 'b', path: '/a/b' }])
  })
  test('names split before the extension', () => {
    expect(split('world.tar.gz')).toEqual(['world', '.tar.gz'])
    expect(split('paper-1.21.jar')).toEqual(['paper-1.21', '.jar'])
    expect(split('.env')).toEqual(['.env', ''])
    expect(freeName('a.yml', new Set(['a-copy.yml']))).toBe('a-copy-2.yml')
    expect(freeName('world.zip', new Set(), '')).toBe('world.zip')
  })
  test('kinds', () => {
    expect(kindOf(entry('Server.PROPERTIES'))).toBe('config')
    expect(extractable(entry('pack.tar.gz'))).toBe(true)
    expect(extractable(entry('latest.log.gz'))).toBe(false)
  })
  test('folders stay on top and numbers count', () => {
    const list = [entry('log-10', { size: 1 }), entry('log-2', { size: 9 }), entry('z', { type: 'dir' })]
    const names = (key: 'name' | 'size', down: boolean) => sorted(list, { key, down }).map((e) => e.name)
    expect(names('name', false)).toEqual(['z', 'log-2', 'log-10'])
    expect(names('name', true)).toEqual(['z', 'log-10', 'log-2'])
    expect(names('size', true)).toEqual(['z', 'log-2', 'log-10'])
  })
})

describe('selection', () => {
  const order = ['a', 'b', 'c', 'd']
  test('a range turns around its anchor', () => {
    const s = new Selection()
    s.only('c')
    s.extend(order, 'd')
    expect([...s.picked]).toEqual(['c', 'd'])
    s.extend(order, 'a')
    expect([...s.picked]).toEqual(['a', 'b', 'c'])
    expect(s.cursor).toBe('a')
  })
  test('forgets what is gone', () => {
    const s = new Selection()
    s.all(order)
    s.cursor = 'b'
    s.prune(['a', 'c'])
    expect([...s.picked]).toEqual(['a', 'c'])
    expect(s.cursor).toBeNull()
  })
})
