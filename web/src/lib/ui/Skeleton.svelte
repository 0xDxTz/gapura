<script lang="ts">
  /** Placeholder that keeps the layout. Invisible for 200ms, so quick loads never flash. */
  let { height = 16, width = '100%', count = 1, gap = 12 }: {
    height?: number
    width?: string
    count?: number
    gap?: number
  } = $props()
</script>

<div style:gap="{gap}px" aria-hidden="true">
  {#each { length: count }, i (i)}<i style:height="{height}px" style:width></i>{/each}
</div>

<style>
  div {
    display: grid;
    animation: appear 0.2s 0.2s both;
  }
  i {
    border-radius: var(--r-small);
    background: var(--raised);
  }
  @keyframes appear {
    from {
      opacity: 0;
    }
  }
</style>
