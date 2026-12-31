import type { Node } from '$lib/api'

const TITLES: Record<string, string> = { linux: 'Linux', macos: 'macOS', windows: 'Windows' }

/** "Linux" or "Linux, Windows": names people know, the same in every language. */
export const systemNames = (systems: readonly string[]): string => systems.map((s) => TITLES[s] ?? s).join(', ')

/** Whether a node can run what is made for these systems. */
export const fits = (systems: readonly string[], node: Pick<Node, 'system'>): boolean => systems.includes(node.system)

/** With no node at all nothing is ruled out: the next one may be anything. */
export const fitsSome = (systems: readonly string[], nodes: readonly Pick<Node, 'system'>[]): boolean =>
  !nodes.length || nodes.some((n) => fits(systems, n))
