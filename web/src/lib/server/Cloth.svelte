<script lang="ts">
  import Emblem from '$ui/Emblem.svelte'
  import type { Snippet } from 'svelte'

  /** The head of a server's page, on pages where there is no server yet: words on plain stone, the cloth beside them. */
  interface Props {
    seed: string
    color: string
    /** Stands on the cloth. */
    actions?: Snippet
    children: Snippet
  }
  let { seed, color, actions, children }: Props = $props()
</script>

<header>
  <div class="cloth"><Emblem kind="band" {seed} {color} /></div>
  <div class="plinth">
    <Emblem {seed} {color} size={64} />
    <div class="words">{@render children()}</div>
  </div>
  {#if actions}<div class="actions">{@render actions()}</div>{/if}
</header>

<style>
  header {
    position: relative;
    display: flex;
    align-items: stretch;
    height: 132px;
    margin-bottom: 28px;
    overflow: hidden;
    border-radius: var(--r-panel);
  }
  .cloth {
    position: absolute;
    inset: 0 0 0 30%;
  }
  .plinth {
    --step: 16px;
    position: relative;
    display: flex;
    align-items: center;
    gap: 20px;
    width: min(720px, 72%);
    padding-right: calc(var(--step) * 6);
    background: var(--bg);
    clip-path: polygon(
      0 0,
      calc(100% - 4 * var(--step)) 0,
      calc(100% - 4 * var(--step)) 25%,
      calc(100% - 3 * var(--step)) 25%,
      calc(100% - 3 * var(--step)) 50%,
      calc(100% - 2 * var(--step)) 50%,
      calc(100% - 2 * var(--step)) 75%,
      calc(100% - var(--step)) 75%,
      calc(100% - var(--step)) 101%,
      0 101%
    );
  }
  .words {
    flex: 1;
    min-width: 0;
  }
  .actions {
    position: relative;
    display: flex;
    gap: 8px;
    margin: auto 24px auto auto;
  }
  @media (max-width: 719px) {
    header {
      flex-direction: column-reverse;
      height: auto;
      margin-bottom: 20px;
      padding-top: 72px;
      overflow: visible;
    }
    .cloth {
      inset: 0 0 auto;
      height: 72px;
      overflow: hidden;
      border-radius: var(--r-panel);
    }
    .actions {
      position: absolute;
      top: 0;
      right: 0;
      align-items: center;
      height: 72px;
      margin: 0 12px;
    }
    .plinth {
      width: 100%;
      gap: 14px;
      padding: 14px 0 0;
      clip-path: none;
    }
    .plinth > :global(svg) {
      width: 52px;
      height: 52px;
    }
  }
</style>
