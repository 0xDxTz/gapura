<script lang="ts">
  import Languages from '@lucide/svelte/icons/languages'
  import { i18n } from '$lib/i18n'
  import { session } from '$lib/live/session.svelte'
  import type { Snippet } from 'svelte'
  import Logo from './Logo.svelte'

  /**
   * The way in: a split gate (candi bentar), its two halves cut straight where
   * you pass and stepped where they meet the sky. The form stands in the opening.
   */
  let { title, text, children }: { title: string; text?: string; children: Snippet } = $props()

  // Each tier: how far it reaches from the opening, and how tall it is. A cornice
  // slightly wider than the wall below it closes every tier, as in carved stone.
  const TIERS: [reach: number, height: number][] = [
    [30, 50], [60, 56], [96, 66], [140, 80], [192, 96], [250, 114], [316, 140], [392, 214],
  ]
  const HEIGHT = 900
  const WIDTH = 420

  /** Outline and carved lines of the right half, opening on the left at x = 0. */
  const { outline, courses } = (() => {
    let y = HEIGHT - TIERS.reduce((sum, [, height]) => sum + height, 0)
    let path = `M0 ${y - 46}C2 ${y - 26} 14 ${y - 22} 14 ${y - 8}V${y}`
    const lines: string[] = []
    for (const [reach, height] of TIERS) {
      const lip = 9
      path += `H${reach}V${y + 7}H${reach + lip}V${y + 19}H${reach}V${y + height}`
      lines.push(`M0 ${y + 7}H${reach + lip}M0 ${y + 19}H${reach + lip}`)
      if (height > 80) lines.push(`M0 ${y + 27}H${reach}M26 ${y + height - 14}V${y + 41}H${reach - 22}V${y + height - 14}z`)
      y += height
    }
    return { outline: `${path}H0z`, courses: lines.join('') }
  })()
</script>

{#snippet half(side: 'left' | 'right')}
  <svg class={side} viewBox="0 0 {WIDTH} {HEIGHT}" preserveAspectRatio="xMinYMax meet" aria-hidden="true">
    <path class="wall" d={outline} />
    <path class="course" d={courses} />
  </svg>
{/snippet}

<div class="scene">
  {@render half('left')}
  <main>
    <div class="mark"><Logo size={30} /></div>
    <h1>{title}</h1>
    {#if text}<p>{text}</p>{/if}
    {@render children()}
  </main>
  {@render half('right')}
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
  svg {
    position: absolute;
    bottom: 0;
    height: min(100%, 940px);
    aspect-ratio: 420 / 900;
  }
  .right {
    left: calc(50% + 232px);
  }
  .left {
    right: calc(50% + 232px);
    transform: scaleX(-1);
  }
  .wall {
    fill: light-dark(var(--raised), var(--surface));
    stroke: var(--line);
    stroke-width: 1.2;
  }
  .course {
    fill: none;
    stroke: var(--line);
    stroke-width: 1.2;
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
    svg {
      top: -8px;
      bottom: auto;
      height: 236px;
    }
    .right {
      left: calc(50% + 26px);
    }
    .left {
      right: calc(50% + 26px);
    }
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
