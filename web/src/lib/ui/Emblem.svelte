<script lang="ts">
  import { emblemSpec, emblemTile, type EmblemSpec } from '$lib/emblem'

  /**
   * A server's batik emblem. `tile` is the small square used to recognise it in
   * lists; `band` the quiet cloth behind its title. Used nowhere else.
   */
  interface Props {
    /** The server's `emblem`, else its id; a template's id. */
    seed: string | undefined
    /** The template's colour. */
    color: string
    kind?: 'tile' | 'band'
    size?: number
    /** Overrides the hash; only for showing all motifs. */
    spec?: EmblemSpec
  }
  let { seed, color, kind = 'tile', size = 40, spec }: Props = $props()

  const id = $props.id()
  const chosen = $derived(spec ?? emblemSpec(seed ?? ''))
  const tile = $derived(emblemTile(chosen))
  const transform = $derived.by(() => {
    const centre = `translate(${-tile.width / 2} ${-tile.height / 2})`
    if (kind === 'band') return `rotate(${tile.rotate}) scale(1.05) ${centre}`
    return `translate(${size / 2} ${size / 2}) rotate(${tile.rotate}) scale(${size / tile.span}) ${centre}`
  })
</script>

<svg
  class={[kind, `s${chosen.scheme}`]}
  style:--tint={color || '#8a9a90'}
  width={kind === 'tile' ? size : '100%'}
  height={kind === 'tile' ? size : '100%'}
  viewBox={kind === 'tile' ? `0 0 ${size} ${size}` : undefined}
  aria-hidden="true"
>
  <defs>
    <pattern {id} width={tile.width} height={tile.height} patternUnits="userSpaceOnUse" patternTransform={transform}>
      {#each tile.shapes as shape, i (i)}<path class={shape.ink} d={shape.d} />{/each}
    </pattern>
  </defs>
  <rect class="ground" width="100%" height="100%" />
  <rect fill="url(#{id})" width="100%" height="100%" />
</svg>

<style>
  /* Lightness and strength are ours, only the hue is the template's: any colour gives a good emblem. */
  svg {
    --deep: oklch(from var(--tint) 0.3 min(c, 0.075) h);
    --mid: oklch(from var(--tint) 0.6 min(c, 0.12) h);
    --pale: oklch(from var(--tint) 0.8 min(c, 0.11) h);
    --cream: oklch(from var(--tint) 0.94 min(c, 0.03) h);
  }
  .tile {
    border-radius: 22%;
  }
  .s0 {
    --ground: var(--deep);
    --figure: var(--pale);
    --detail: var(--cream);
  }
  .s1 {
    --ground: var(--mid);
    --figure: var(--cream);
    --detail: var(--deep);
  }
  .s2 {
    --ground: var(--deep);
    --figure: var(--cream);
    --detail: var(--mid);
  }
  .s3 {
    --ground: var(--cream);
    --figure: var(--mid);
    --detail: var(--deep);
  }
  .band {
    display: block;
    --ground: light-dark(oklch(from var(--tint) 0.93 min(c, 0.018) h), oklch(from var(--tint) 0.23 min(c, 0.03) h));
    --figure: light-dark(oklch(from var(--tint) 0.865 min(c, 0.04) h), oklch(from var(--tint) 0.315 min(c, 0.05) h));
    --detail: light-dark(oklch(from var(--tint) 0.79 min(c, 0.055) h), oklch(from var(--tint) 0.41 min(c, 0.065) h));
  }
  .ground {
    fill: var(--ground);
  }
  .figure {
    fill: var(--figure);
  }
  .detail {
    fill: var(--detail);
  }
</style>
