<script lang="ts">
  /** The picture of a project, or its first letter when there is none or it does not load. */
  let { src, name, size = 40 }: { src?: string; name: string; size?: number } = $props()
  let broken = $state(false)
</script>

<span style:--size="{size}px" aria-hidden="true">
  {#if src && !broken}
    <img {src} alt="" width={size} height={size} loading="lazy" decoding="async" onerror={() => (broken = true)} />
  {:else}
    {[...name][0]?.toUpperCase()}
  {/if}
</span>

<style>
  span {
    display: grid;
    place-items: center;
    flex: none;
    width: var(--size);
    height: var(--size);
    border-radius: 22%;
    background: var(--press);
    color: var(--ink-2);
    font-weight: 700;
    font-size: calc(var(--size) * 0.42);
    overflow: hidden;
  }
  img {
    display: block;
    width: 100%;
    height: 100%;
    object-fit: cover;
  }
</style>
