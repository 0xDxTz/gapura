import type { FileEntry } from '$lib/api'

/** Paths are absolute from the server's folder: "/plugins/config.yml". The folder itself is "/". */
export const join = (dir: string, name: string) => (dir === '/' ? `/${name}` : `${dir}/${name}`)
export const base = (path: string) => path.slice(path.lastIndexOf('/') + 1)
export const parent = (path: string) => path.slice(0, path.lastIndexOf('/')) || '/'
/** Whether `path` is `dir` or anywhere below it. */
export const within = (path: string, dir: string) => dir === '/' || path === dir || path.startsWith(`${dir}/`)

/** The entry of `dir` that leads to `path`, or null when `path` is not below it. */
export function stepTowards(path: string, dir: string): string | null {
  if (path === dir || !within(path, dir)) return null
  return join(dir, path.slice(dir === '/' ? 1 : dir.length + 1).split('/')[0]!)
}

/** Whatever someone puts in the address, made canonical. */
export const clean = (path: string) =>
  `/${path.split('/').filter((part) => part && part !== '.' && part !== '..').join('/')}`

/** [{ name: 'plugins', path: '/plugins' }, …] without the root. */
export const crumbs = (path: string) =>
  path.split('/').filter(Boolean).map((name, i, all) => ({ name, path: `/${all.slice(0, i + 1).join('/')}` }))

const DOUBLE = /\.(tar\.\w+|dat_old)$/i
/** Splits "world.tar.gz" into ["world", ".tar.gz"]; a leading dot belongs to the name. */
export function split(name: string): [stem: string, ext: string] {
  const at = DOUBLE.exec(name)?.index ?? name.lastIndexOf('.')
  return at > 0 ? [name.slice(0, at), name.slice(at)] : [name, '']
}
export const ext = (name: string) => split(name)[1].slice(1).toLowerCase()

/** "config.yml" -> "config-copy.yml", "config-copy-2.yml", … whichever is not taken. */
export function freeName(name: string, taken: ReadonlySet<string>, suffix = '-copy'): string {
  const [stem, end] = split(name)
  for (let n = 1; ; n++) {
    const next = `${stem}${suffix}${n > 1 ? `-${n}` : ''}${end}`
    if (!taken.has(next)) return next
  }
}

export const validName = (name: string) => name !== '' && name !== '.' && name !== '..' && !name.includes('/')

const set = (list: string) => new Set(list.split(' '))
const ARCHIVE = set('zip tar tgz tar.gz tar.zst tar.bz2')
const PACKED = set('tar.xz gz bz2 xz zst 7z rar')
const PICTURE = set('png jpg jpeg gif webp')
const PROGRAM = set('jar dll so exe bin class wasm')
const DATA = set('db sqlite sqlite3 dat dat_old mca mcr nbt sav db3')
const CONFIG = set('yml yaml toml properties ini conf cfg config json json5 jsonc env')
const CODE = set('js ts lua py sh bat ps1 cmd java xml html css sk mcfunction sql')
const TEXT = set('txt md log csv')

export type Kind = 'dir' | 'link' | 'archive' | 'picture' | 'program' | 'data' | 'config' | 'code' | 'text' | 'other'

export function kindOf(entry: Pick<FileEntry, 'name' | 'type'>): Kind {
  if (entry.type === 'dir') return 'dir'
  if (entry.type === 'symlink') return 'link'
  const e = ext(entry.name)
  if (ARCHIVE.has(e) || PACKED.has(e)) return 'archive'
  if (PICTURE.has(e)) return 'picture'
  if (PROGRAM.has(e)) return 'program'
  if (DATA.has(e)) return 'data'
  if (CONFIG.has(e)) return 'config'
  if (CODE.has(e)) return 'code'
  if (TEXT.has(e)) return 'text'
  return 'other'
}

/** The node can only unpack some archives. */
export const extractable = (entry: FileEntry) => entry.type === 'file' && ARCHIVE.has(ext(entry.name))

export type SortKey = 'name' | 'size' | 'modified'
export interface Sort {
  key: SortKey
  down: boolean
}

const names = new Intl.Collator(undefined, { numeric: true, sensitivity: 'base' })

/** Folders stay on top whichever way one sorts. */
export function sorted(entries: readonly FileEntry[], { key, down }: Sort): FileEntry[] {
  const sign = down ? -1 : 1
  return [...entries].sort((a, b) => {
    const folders = Number(b.type === 'dir') - Number(a.type === 'dir')
    if (folders) return folders
    const order =
      key === 'size' ? a.size - b.size : key === 'modified' ? (a.modified < b.modified ? -1 : Number(a.modified > b.modified)) : 0
    return sign * (order || names.compare(a.name, b.name))
  })
}
