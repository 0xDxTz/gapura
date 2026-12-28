import type { BackupStorage } from '$lib/api'

/** Services people keep backups with. Each asks for one thing from which the address follows. */
export type Provider = 'aws' | 'r2' | 'b2' | 'minio' | 'other'

interface Preset {
  name: string
  /** What stands in the middle of the address: a region or the number of the account. */
  part?: 'region' | 'account'
  example: string
  endpoint?: (part: string) => string
  /** Finds that part in a saved address. */
  pattern?: RegExp
  /** Always the same for this service. */
  region?: string
  pathStyle: boolean
  /** Where keys are made. */
  keys?: string
}

export const PROVIDERS: Record<Provider, Preset> = {
  aws: {
    name: 'AWS S3', part: 'region', example: 'eu-central-1', pathStyle: false,
    endpoint: (region) => `https://s3.${region}.amazonaws.com`, pattern: /^https:\/\/s3\.([a-z0-9-]+)\.amazonaws\.com$/,
    keys: 'https://console.aws.amazon.com/iam/home#/users',
  },
  r2: {
    name: 'Cloudflare R2', part: 'account', example: '0123456789abcdef0123456789abcdef', region: 'auto', pathStyle: true,
    endpoint: (account) => `https://${account}.r2.cloudflarestorage.com`, pattern: /^https:\/\/([a-z0-9.]+)\.r2\.cloudflarestorage\.com$/,
    keys: 'https://dash.cloudflare.com/?to=/:account/r2/api-tokens',
  },
  b2: {
    name: 'Backblaze B2', part: 'region', example: 'eu-central-003', pathStyle: false,
    endpoint: (region) => `https://s3.${region}.backblazeb2.com`, pattern: /^https:\/\/s3\.([a-z0-9-]+)\.backblazeb2\.com$/,
    keys: 'https://secure.backblaze.com/app_keys.htm',
  },
  minio: { name: 'MinIO', example: 'https://minio.example.com', region: 'us-east-1', pathStyle: true },
  other: { name: '', example: 'https://s3.example.com', pathStyle: true },
}
export const ORDER = Object.keys(PROVIDERS) as Provider[]

/** Which of them a saved address belongs to, and its part. */
export function recognise(storage: BackupStorage): { provider: Provider; part: string } {
  for (const provider of ORDER) {
    const found = PROVIDERS[provider].pattern?.exec(storage.endpoint)
    if (found) return { provider, part: found[1]! }
  }
  return { provider: storage.configured ? 'other' : 'aws', part: '' }
}

/** Address and region for what was typed. */
export function addressOf(provider: Provider, part: string, endpoint: string, region: string) {
  const preset = PROVIDERS[provider]
  const clean = part.trim().toLowerCase()
  if (!preset.endpoint) return { endpoint: endpoint.trim(), region: region.trim() || (preset.region ?? '') }
  return { endpoint: clean && preset.endpoint(clean), region: preset.region ?? clean }
}
