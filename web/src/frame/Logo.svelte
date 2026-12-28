<script lang="ts">
  import { session } from '$lib/live/session.svelte'

  /** The split gate. The only thing that is gold without asking to be pressed. */
  let { size = 26, name = true }: { size?: number; name?: boolean } = $props()
</script>

<span>
  <svg width={size} height={size} viewBox="0 0 32 32" aria-hidden="true">
    <path d="M14.2 2.5 11.6 6.4V10H8.8v4.7H6.2v5H3.8v4.8H1.5v5h12.7z" />
    <path d="m17.8 2.5 2.6 3.9V10h2.8v4.7h2.6v5h2.4v4.8h2.3v5H17.8z" />
  </svg>
  {#if name}<b>{session.brand}</b>{:else}<span class="sr">{session.brand}</span>{/if}
</span>

<style>
  span {
    display: inline-flex;
    align-items: center;
    gap: 10px;
  }
  path {
    fill: var(--gold);
  }
  b {
    font-size: 1.125rem;
    font-weight: 700;
    letter-spacing: -0.02em;
    color: var(--ink);
  }
</style>
