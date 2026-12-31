import type { TemplateSummary } from '$lib/api'
import type { PlainKey } from '$lib/i18n'

/** The categories of internal/template, in the order people look for them. */
const ORDER = ['minecraft', 'survival', 'sandbox', 'shooter', 'racing', 'voice', 'generic'] as const

/** Where most people should begin; the others are for those who know why. */
const START = ['minecraft-bedrock', 'minecraft-paper', 'minecraft-vanilla']
const rank = (id: string) => (START.includes(id) ? START.indexOf(id) : START.length)

const known = (category: string): category is (typeof ORDER)[number] => (ORDER as readonly string[]).includes(category)

export const categoryKey = (category: string): PlainKey => `category.${known(category) ? category : 'generic'}`

/** Templates by category; inside one, what this panel uses most comes first. */
export function byCategory(templates: readonly TemplateSummary[]): { category: string; rows: TemplateSummary[] }[] {
  const groups = Map.groupBy(templates, (t) => (known(t.category) ? t.category : 'generic'))
  return ORDER.filter((c) => groups.has(c)).map((category) => ({
    category,
    rows: groups.get(category)!.toSorted((a, b) => b.server_count - a.server_count || rank(a.id) - rank(b.id) || a.game.localeCompare(b.game) || a.name.localeCompare(b.name)),
  }))
}
