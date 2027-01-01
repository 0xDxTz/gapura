import type { ServerDetail } from '$lib/api'

/** Settings that decide which version of a game opens the world; those of loaders, Java and plugins do not. */
const KEYS = /^(VERSION|(MINECRAFT|MC|VANILLA|BEDROCK|TERRARIA)_VERSION)$/
const WITHOUT_WORLD = ['minecraft-velocity']

type Known = Pick<ServerDetail, 'template_id' | 'template' | 'variables'>

/** The setting that fetches another version every few weeks, such as "latest", or null when it names one. */
export function movingVersion({ template_id, template, variables }: Known): { name: string; value: string } | null {
  if (WITHOUT_WORLD.includes(template_id)) return null
  for (const v of template.variables) {
    const value = variables[v.key]
    if (KEYS.test(v.key) && value && !/^\d/.test(value)) return { name: v.name, value }
  }
  return null
}
