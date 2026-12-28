import { expect, test } from 'vitest'
import { device } from '$lib/device'

test('names browsers that pretend to be others', () => {
  const chrome = 'Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/149.0.0.0 Safari/537.36'
  expect(device(chrome)).toEqual({ browser: 'Chrome', system: 'Linux', kind: 'desktop' })
  expect(device(chrome.replace('X11; Linux x86_64', 'Windows NT 10.0; Win64') + ' Edg/149.0')).toMatchObject({ browser: 'Edge', system: 'Windows' })
  expect(
    device('Mozilla/5.0 (iPhone; CPU iPhone OS 19_1 like Mac OS X) AppleWebKit/605.1.15 Version/19.1 Mobile/15E148 Safari/604.1'),
  ).toEqual({ browser: 'Safari', system: 'iPhone', kind: 'phone' })
})

test('leaves programs recognisable', () => {
  expect(device('curl/8.9.1')).toEqual({ browser: 'curl', system: '', kind: 'program' })
  expect(device('')).toEqual({ browser: '', system: '', kind: 'program' })
})
