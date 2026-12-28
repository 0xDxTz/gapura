import { expect, test } from 'vitest'
import type { BackupStorage } from '$lib/api'
import { addressOf, ORDER, PROVIDERS, recognise } from '../src/pages/admin/settings/providers'

const saved = (endpoint: string) => ({ configured: true, endpoint }) as BackupStorage

test('every address a preset makes is recognised again', () => {
  for (const provider of ORDER) {
    const { endpoint, example } = PROVIDERS[provider]
    if (endpoint) expect(recognise(saved(endpoint(example)))).toEqual({ provider, part: example })
  }
  expect(recognise(saved('https://minio.example.com')).provider).toBe('other')
})

test('a region or an account is all a preset needs', () => {
  expect(addressOf('aws', ' EU-central-1 ', '', '')).toEqual({ endpoint: 'https://s3.eu-central-1.amazonaws.com', region: 'eu-central-1' })
  expect(addressOf('r2', 'abc', '', '')).toEqual({ endpoint: 'https://abc.r2.cloudflarestorage.com', region: 'auto' })
  expect(addressOf('aws', '', '', '').endpoint).toBe('')
  expect(addressOf('minio', '', 'http://10.0.0.2:9000', '')).toEqual({ endpoint: 'http://10.0.0.2:9000', region: 'us-east-1' })
})
