/**
 * The public page of a server opens in a tab of its own, which would start a
 * demo of its own. So the panel's tab leaves what strangers may see in the
 * browser's storage: stop the server here, and the page there says so.
 */
import type { PublicStatus, State } from '$lib/api'
import { load, save } from '$lib/storage'
import type { Runner } from './engine'
import { nowIso } from './random'

const KEY = 'mock.pages'
const FRESH = 15_000
const KEPT = 864e5
type Pages = Record<string, { at: number; status: PublicStatus }>

export function publicOf({ s }: Runner): PublicStatus {
  const { name, game, color, emblem, state, address, stats, public_status } = s.detail
  const players = state === 'running' ? stats?.players : undefined
  return {
    name, game, color, emblem, address, updated_at: nowIso(),
    state: (state === 'running' ? 'online' : state === 'starting' || state === 'sleeping' ? state : 'offline') as State,
    players: players && { ...players, names: public_status.show_players ? players.names : undefined },
  }
}

export function sharePages(runners: Iterable<Runner>) {
  const now = Date.now()
  const pages: Pages = Object.fromEntries(Object.entries(load<Pages>(KEY, {})).filter(([, p]) => now - p.at < KEPT))
  for (const r of runners) if (r.s.detail.public_status.slug) pages[r.s.detail.public_status.slug] = { at: now, status: publicOf(r) }
  save(KEY, pages)
}

/** What another tab says about a page. The page of the demo's own server needs nobody to be there. */
export function pageOf(slug: string): PublicStatus | undefined {
  const page = load<Pages>(KEY, {})[slug]
  if (!page || Date.now() - page.at > (slug === 'survival' ? FRESH : KEPT)) return
  return { ...page.status, updated_at: nowIso() }
}
