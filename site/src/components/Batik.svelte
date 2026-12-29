<script lang="ts">
  import Emblem from '$lib/ui/Emblem.svelte'

  /** The emblems of the panel, drawn while the site is built. */
  let { items, kind = 'tile', size = 120 }: { items: { id: string; color: string }[]; kind?: 'tile' | 'band'; size?: number } = $props()
</script>

{#each items as item (item.id)}<Emblem seed={item.id} color={item.color} {kind} {size} />{/each}
