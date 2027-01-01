<script lang="ts">
  import { HEIGHT, WIDTH, courses, outline } from './gate'

  /**
   * The two halves of a split gate (candi bentar), cut straight where one
   * passes and stepped where they meet the sky. They stand left and right of
   * the middle of their positioned parent, `--opening` apart from it.
   */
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
