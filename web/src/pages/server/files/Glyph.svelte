<script lang="ts">
  import Database from '@lucide/svelte/icons/database'
  import File from '@lucide/svelte/icons/file'
  import FileArchive from '@lucide/svelte/icons/file-archive'
  import FileCode from '@lucide/svelte/icons/file-code-corner'
  import FileCog from '@lucide/svelte/icons/file-cog'
  import FileImage from '@lucide/svelte/icons/file-image'
  import FileSymlink from '@lucide/svelte/icons/file-symlink'
  import FileText from '@lucide/svelte/icons/file-text'
  import Folder from '@lucide/svelte/icons/folder'
  import Package from '@lucide/svelte/icons/package'
  import type { FileEntry } from '$lib/api'
  import type { Icon } from '$ui/icon'
  import { kindOf, type Kind } from './paths'

  let { entry, size = 18 }: { entry: Pick<FileEntry, 'name' | 'type'>; size?: number } = $props()

  const ICONS: Record<Kind, Icon> = {
    dir: Folder, link: FileSymlink, archive: FileArchive, picture: FileImage, program: Package,
    data: Database, config: FileCog, code: FileCode, text: FileText, other: File,
  }
  const kind = $derived(kindOf(entry))
  const Shape = $derived(ICONS[kind])
</script>

<!-- Folders are filled, so they stand out from files without a second colour. -->
<span class={{ dir: kind === 'dir' }}><Shape {size} strokeWidth={1.7} /></span>

<style>
  span {
    color: var(--ink-3);
  }
  .dir {
    color: var(--ink-2);
  }
  .dir :global(svg) {
    fill: color-mix(in oklab, var(--ink-2) 28%, transparent);
  }
</style>
