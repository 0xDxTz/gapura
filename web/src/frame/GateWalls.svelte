<script lang="ts">
  /**
   * The two halves of a split gate (candi bentar), cut straight where one
   * passes and stepped where they meet the sky. They stand left and right of
   * the middle of their positioned parent, `--opening` apart from it.
   */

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

{@render half('left')}
{@render half('right')}

<style>
  svg {
    position: absolute;
    bottom: 0;
    height: min(100%, 940px);
    aspect-ratio: 420 / 900;
  }
  .right {
    left: calc(50% + var(--opening, 232px));
  }
  .left {
    right: calc(50% + var(--opening, 232px));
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
  /* On a phone the gate stands above what it leads to. */
  @media (max-width: 899px) {
    svg {
      top: -8px;
      bottom: auto;
      height: 236px;
    }
    .right {
      left: calc(50% + var(--opening-phone, 26px));
    }
    .left {
      right: calc(50% + var(--opening-phone, 26px));
    }
  }
</style>
