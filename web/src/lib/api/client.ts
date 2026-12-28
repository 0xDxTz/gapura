import { i18n, t } from '$lib/i18n'
import { transport } from './transport'
import type { Error as ErrorBody } from './types.gen'

export type ErrorCode =
  | 'unauthorized'
  | 'forbidden'
  | 'not_found'
  | 'invalid'
  | 'conflict'
  | 'rate_limited'
  | 'node_offline'
  | 'quota_exceeded'
  | 'totp_required'
  | 'internal'
  /** The panel did not answer at all. */
  | 'network'

/** Every failed request rejects with this. `message` can be shown as it is. */
export class ApiError extends Error {
  constructor(
    readonly status: number,
    readonly code: ErrorCode,
    message: string,
    readonly fields: Record<string, string> = {},
  ) {
    super(message)
    this.name = 'ApiError'
  }
}

type Query = Record<string, string | number | boolean | undefined>

export interface RequestOptions {
  query?: Query
  json?: unknown
  body?: BodyInit
  headers?: Record<string, string>
  signal?: AbortSignal
}

let onUnauthorized = () => {}
/** Called when a request finds the session gone (not on a failed sign-in). */
export function whenUnauthorized(fn: () => void) {
  onUnauthorized = fn
}

export function url(path: string, query?: Query): string {
  const params = new URLSearchParams()
  for (const [key, value] of Object.entries(query ?? {})) {
    if (value !== undefined && value !== false) params.set(key, value === true ? '1' : String(value))
  }
  return params.size ? `${path}?${params}` : path
}

export async function send(method: string, path: string, opts: RequestOptions = {}): Promise<Response> {
  const headers: Record<string, string> = { Accept: 'application/json', ...opts.headers }
  let body = opts.body
  if (opts.json !== undefined) {
    headers['Content-Type'] = 'application/json'
    body = JSON.stringify(opts.json)
  }
  return settle(transport.fetch(url(path, opts.query), { method, headers, body, signal: opts.signal }), path)
}

/** Turns a raw response into a good one or an ApiError. */
export async function settle(pending: Promise<Response>, path: string): Promise<Response> {
  let res: Response
  try {
    res = await pending
  } catch (e) {
    if (e instanceof DOMException && e.name === 'AbortError') throw e
    throw new ApiError(0, 'network', t('error.network'))
  }
  if (res.ok) return res
  const error = await toError(res)
  if (error.code === 'unauthorized' && !path.startsWith('/api/auth/')) onUnauthorized()
  throw error
}

async function toError(res: Response): Promise<ApiError> {
  try {
    const body = (await res.json()) as ErrorBody
    if (body.code) {
      const fields = Object.entries(body.fields ?? {}).map(([name, text]) => [name, i18n.server(text)])
      return new ApiError(res.status, body.code as ErrorCode, i18n.server(body.message), Object.fromEntries(fields))
    }
  } catch {
    // Not ours: a proxy in front of the panel answered with its own page.
  }
  const down = res.status === 502 || res.status === 503 || res.status === 504
  return new ApiError(res.status, down ? 'network' : 'internal', t(down ? 'error.network' : 'error.internal'))
}

export async function request<T>(method: string, path: string, opts?: RequestOptions): Promise<T> {
  const res = await send(method, path, opts)
  const text = await res.text()
  return (text ? JSON.parse(text) : undefined) as T
}
