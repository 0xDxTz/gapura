import { readFileSync, readdirSync } from 'node:fs'
import { parse } from 'yaml'

// `astro` always runs in site/, also from make and CI.
const dir = '../templates'

/** How far a template was tested, from least to most. internal/template checks the field, docs/status.md explains it. */
const LEVELS = ['starts', 'answers', 'joined', 'played'] as const
type Evidence = (typeof LEVELS)[number]

export interface Template { id: string; name: string; game: string; category: string; color: string; evidence?: Evidence }
export const templates = readdirSync(dir)
  .filter((f) => f.endsWith('.yaml'))
  .map((f) => parse(readFileSync(`${dir}/${f}`, 'utf8')) as Template)

const isGame = (t: Template) => t.category !== 'voice' && t.category !== 'generic'
const distinct = (list: Template[]) => new Set(list.map((t) => t.game.split(':')[0])).size
/** Minecraft and Terraria have several templates; the one that got furthest counts for the game. */
const reached = (level: Evidence) => distinct(templates.filter((t) => isGame(t) && t.evidence && LEVELS.indexOf(t.evidence) >= LEVELS.indexOf(level)))
export const counts = {
  templates: templates.length,
  games: distinct(templates.filter(isGame)),
  joined: reached('joined'),
  answered: reached('answers') - reached('joined'),
  voice: distinct(templates.filter((t) => t.category === 'voice')),
}

export function template(id: string): Template {
  const found = templates.find((t) => t.id === id)
  if (!found) throw new Error(`There is no template "${id}"; the site shows it`)
  return found
}

/** Real lines of a template: top-level keys in order, each cut to `lines`, from the line with `at` on. */
export function excerpt(id: string, parts: [key: string, lines: number, at?: string][]): string {
  const source = readFileSync(`${dir}/${id}.yaml`, 'utf8').split('\n')
  return parts
    .map(([key, lines, at]) => {
      const from = source.findIndex((l) => l.startsWith(`${key}:`))
      if (from === -1) throw new Error(`${id}.yaml has no "${key}"; update the excerpt`)
      let to = from + 1
      while (to < source.length && /^(\s|$)/.test(source[to]!)) to++
      const [head, ...rest] = source.slice(from, to)
      const start = at ? rest.findIndex((l) => l.includes(at)) : 0
      if (start === -1) throw new Error(`${id}.yaml has no "${at}"; update the excerpt`)
      const shown = rest.slice(start, start + lines)
      return [head, ...shown, ...(rest.length > start + lines ? ['  # …'] : [])].join('\n')
    })
    .join('\n')
}
