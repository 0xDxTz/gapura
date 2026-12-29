<script lang="ts">
  import Emblem from '$lib/ui/Emblem.svelte'
  import GateWalls from '$web/frame/GateWalls.svelte'

  /** The product's own drawings: the walls of the sign-in page, and a cloth to hang between them. */
  let { part }: { part: 'walls' | 'cloth' } = $props()
</script>

{#if part === 'walls'}
  <GateWalls />
{:else}
  <Emblem seed="" color="#3f8f5b" kind="band" spec={{ motif: 'kawung', scheme: 0, cut: 0, flip: false }} />
{/if}
