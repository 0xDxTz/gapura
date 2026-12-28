<script lang="ts">
  import Languages from '@lucide/svelte/icons/languages'
  import { i18n } from '$lib/i18n'
  import { session } from '$lib/live/session.svelte'
  import type { Snippet } from 'svelte'
  import GateWalls from './GateWalls.svelte'
  import Logo from './Logo.svelte'

  /**
   * The way in: a split gate (candi bentar), its two halves cut straight where
   * you pass and stepped where they meet the sky. The form stands in the opening.
   */
  let { title, text, children }: { title: string; text?: string; children: Snippet } = $props()
</script>

<div class="scene">
  <GateWalls />
  <main>
    <div class="mark"><Logo size={30} /></div>
    <h1>{title}</h1>
    {#if text}<p>{text}</p>{/if}
    {@render children()}
  </main>
  <button type="button" onclick={() => i18n.set(i18n.locale === 'en' ? 'id' : 'en')}>
    <Languages size={15} />{i18n.locale === 'en' ? 'Bahasa Indonesia' : 'English'}
  </button>
  <small>{session.brand} {session.version}</small>
</div>

<style>
  .scene {
    position: relative;
    display: grid;
    grid-template-columns: minmax(0, 1fr) min(400px, 100%) minmax(0, 1fr);
    min-height: 100dvh;
    overflow: hidden;
  }
  main {
    position: relative;
    grid-column: 2;
    align-self: center;
    padding: 72px 24px;
  }
  .mark {
    margin-bottom: 36px;
  }
  h1 {
    font-size: var(--t-28);
    font-weight: 650;
    letter-spacing: -0.02em;
    line-height: 1.25;
  }
  p {
    margin-top: 6px;
    color: var(--ink-2);
  }
  button,
  small {
    position: absolute;
    bottom: 20px;
    font-size: var(--t-13);
    color: var(--ink-3);
  }
  button {
    right: 50%;
    translate: 50%;
    display: flex;
    align-items: center;
    gap: 7px;
    padding: 6px 10px;
    border-radius: var(--r-control);
  }
  button:hover {
    color: var(--ink);
  }
  small {
    display: none;
  }

  /* On a phone the gate stands above the form, and its opening leads down into it. */
  @media (max-width: 899px) {
    .scene {
      border-top: 0;
    }
    main {
      align-self: start;
      padding: 260px 24px 84px;
    }
    main::before {
      content: '';
      position: absolute;
      top: 227px;
      left: 0;
      right: 0;
      border-top: 1px solid var(--line);
    }
    .mark {
      margin-bottom: 20px;
    }
  }
</style>
