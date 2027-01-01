import { expect, test } from 'vitest'
import { fill, find, match } from '$lib/router/match'
import { href } from '$lib/router/router.svelte'

const routes = {
  home: { path: '/' },
  server: { path: '/servers/:id' },
  create: { path: '/servers/new' },
  files: { path: '/servers/:id/files' },
}

test('matches fixed parts and parameters, ignoring a trailing slash', () => {
  expect(match('/servers/:id/files', '/servers/a1/files/')).toEqual({ id: 'a1' })
  expect(match('/servers/:id', '/servers/a1/files')).toBeNull()
  expect(match('/', '/')).toEqual({})
})

test('parameters are decoded; a malformed escape is no match', () => {
  expect(match('/servers/:id', '/servers/a%20b')).toEqual({ id: 'a b' })
  expect(match('/servers/:id', '/servers/%E0%A4%A')).toBeNull()
})

test('a fixed path beats a parameter whatever the order', () => {
  expect(find(routes, '/servers/new')?.name).toBe('create')
  expect(find(routes, '/servers/x')).toEqual({ name: 'server', params: { id: 'x' } })
  expect(find(routes, '/nope')).toBeNull()
})

test('fill is the inverse of match', () => {
  const path = fill('/servers/:id/files', { id: 'a/b c' })
  expect(path).toBe('/servers/a%2Fb%20c/files')
  expect(match('/servers/:id/files', path)).toEqual({ id: 'a/b c' })
})
test('a parameter without a value looks like one, and the others keep theirs', () => {
  expect(href('server.console', { id: 'a1' }, { invite: true })).toBe('/servers/a1?invite')
  expect(href('server.settings', { id: 'a1' }, { invite: true, variable: 'a=b', q: undefined })).toBe('/servers/a1/settings?invite&variable=a%3Db')
})
