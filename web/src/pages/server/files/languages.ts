import { StreamLanguage, type StreamParser } from '@codemirror/language'
import type { Extension } from '@codemirror/state'
import { tags, type Tag } from '@lezer/highlight'
import { ext } from './paths'

/** Enough markdown to read a README by: headings, emphasis, code, links, lists. */
const markdown: StreamParser<{ fence: boolean }> = {
  name: 'markdown',
  startState: () => ({ fence: false }),
  token(stream, state) {
    if (stream.sol() && stream.match(/^\s*(```|~~~)/)) {
      state.fence = !state.fence
      stream.skipToEnd()
      return 'meta'
    }
    if (state.fence) {
      stream.skipToEnd()
      return 'string'
    }
    if (stream.sol() && stream.match(/^#{1,6}\s.*/)) return 'heading'
    if (stream.sol() && stream.match(/^\s*(>|[-*+]\s|\d+\.\s)/)) return 'keyword'
    if (stream.match(/^`[^`]+`/)) return 'string'
    if (stream.match(/^\*\*[^*]+\*\*/)) return 'strong'
    if (stream.match(/^[*_][^*_\s][^*_]*[*_]/)) return 'emphasis'
    if (stream.match(/^!?\[[^\]]*\]\([^)]*\)/) || stream.match(/^https?:\/\/\S+/)) return 'link'
    stream.next()
    stream.eatWhile(/[^`*_[!h]/)
    return null
  },
}

/** Name and grammar per language. Each grammar is a few kilobytes and only fetched when a file needs it. */
const LANGUAGES: Record<string, { files: string; tokens?: Record<string, Tag>; load: () => Promise<StreamParser<unknown>> }> = {
  // These two call a key an atom and a kind of string; to a reader it is a key everywhere.
  YAML: { files: 'yml yaml', tokens: { atom: tags.propertyName, keyword: tags.bool }, load: () => import('@codemirror/legacy-modes/mode/yaml').then((m) => m.yaml) },
  JSON: { files: 'json json5 jsonc mcmeta', tokens: { property: tags.propertyName }, load: () => import('@codemirror/legacy-modes/mode/javascript').then((m) => m.json) },
  Properties: { files: 'properties ini conf cfg env', load: () => import('@codemirror/legacy-modes/mode/properties').then((m) => m.properties) },
  TOML: { files: 'toml', load: () => import('@codemirror/legacy-modes/mode/toml').then((m) => m.toml) },
  Shell: { files: 'sh bash', load: () => import('@codemirror/legacy-modes/mode/shell').then((m) => m.shell) },
  Lua: { files: 'lua', load: () => import('@codemirror/legacy-modes/mode/lua').then((m) => m.lua) },
  JavaScript: { files: 'js mjs cjs ts', load: () => import('@codemirror/legacy-modes/mode/javascript').then((m) => m.typescript) },
  XML: { files: 'xml html', load: () => import('@codemirror/legacy-modes/mode/xml').then((m) => m.xml) },
  Markdown: { files: 'md', load: async () => markdown as StreamParser<unknown> },
}

/** The language of a file, or null for plain text. */
export function languageOf(name: string): { name: string; load: () => Promise<Extension> } | null {
  const e = ext(name) || name.replace(/^\./, '') // ".env"
  for (const [language, { files, tokens, load }] of Object.entries(LANGUAGES)) {
    if (!files.split(' ').includes(e)) continue
    return { name: language, load: async () => StreamLanguage.define({ ...(await load()), tokenTable: tokens }) }
  }
  return null
}
