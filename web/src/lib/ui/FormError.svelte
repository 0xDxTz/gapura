<script lang="ts">
  import CircleAlert from '@lucide/svelte/icons/circle-alert'

  /** Shows form.message above the submit button; renders nothing without one. */
  let { message }: { message: string } = $props()
</script>

{#if message}
  <p role="alert"><CircleAlert size={16} /> <span>{message}</span></p>
{/if}

<style>
  p {
    display: flex;
    gap: 8px;
    padding: 10px 12px;
    border-radius: var(--r-control);
    background: color-mix(in oklab, var(--bad) 10%, var(--surface));
    color: var(--bad);
    font-size: var(--t-13);
  }
  p :global(svg) {
    margin-top: 2px;
  }
  span {
    color: var(--ink);
  }
</style>
