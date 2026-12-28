import { api, ApiError } from '$lib/api'
import { parent, within } from './paths'

/** What was dropped or chosen, as files with their path below the target folder. */
export interface Gathered {
  files: { path: string; file: File }[]
  /** Folders with nothing in them, which no file would create. */
  dirs: string[]
}

export function fromInput(list: FileList): Gathered {
  return { files: [...list].map((file) => ({ path: file.webkitRelativePath || file.name, file })), dirs: [] }
}

/** Walks dropped folders. The entries must be taken before the first await: the event forgets them afterwards. */
export async function fromDrop(data: DataTransfer): Promise<Gathered> {
  const roots = [...data.items].map((item) => item.webkitGetAsEntry()).filter((entry) => entry !== null)
  const found: Gathered = { files: [], dirs: [] }
  await Promise.all(roots.map((entry) => walk(entry, found)))
  return found
}

async function walk(entry: FileSystemEntry, found: Gathered): Promise<void> {
  const path = entry.fullPath.slice(1)
  if (entry.isFile) {
    const file = await new Promise<File>((ok, fail) => (entry as FileSystemFileEntry).file(ok, fail))
    found.files.push({ path, file })
    return
  }
  const reader = (entry as FileSystemDirectoryEntry).createReader()
  const children: FileSystemEntry[] = []
  // A reader hands out a hundred at a time, and an empty list at the end.
  for (;;) {
    const some = await new Promise<FileSystemEntry[]>((ok, fail) => reader.readEntries(ok, fail))
    if (!some.length) break
    children.push(...some)
  }
  if (!children.length) found.dirs.push(path)
  for (const child of children) await walk(child, found)
}

/** Which of the files below `root` exist, asking only about folders that can have them. */
export async function alreadyThere(server: string, paths: readonly string[], root: string): Promise<Set<string>> {
  const found = new Set<string>()
  const missing: string[] = []
  // Sorted, a folder comes before what is in it: when it is not there, neither is the rest.
  for (const dir of [...new Set([root, ...paths.map(parent)])].sort()) {
    if (missing.some((gone) => within(dir, gone))) continue
    try {
      for (const entry of (await api.files.list(server, dir)).entries) if (entry.type !== 'dir') found.add(entry.path)
    } catch (e) {
      if (!(e instanceof ApiError) || e.code !== 'not_found') throw e
      missing.push(dir)
    }
  }
  return new Set(paths.filter((path) => found.has(path)))
}
