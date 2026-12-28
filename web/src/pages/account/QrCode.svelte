<script lang="ts">
  import { t } from '$lib/i18n'

  /** Drawn here, in the browser: the text is a secret and goes nowhere. */
  let { text }: { text: string } = $props()

  const EDGE = 3
  const load = async (text: string) => {
    const { encode } = await import('uqr') // only people who turn on two-step sign-in need it
    const { data, size } = encode(text, { ecc: 'M', border: 0 })
    const path = data.map((row, y) => row.map((on, x) => (on ? `M${x} ${y}h1v1h-1z` : '')).join('')).join('')
    return { path, size: size + 2 * EDGE }
  }
</script>

<div>
  {#await load(text) then { path, size }}
    <svg viewBox="{-EDGE} {-EDGE} {size} {size}" role="img" aria-label={t('account.totp.qr')} shape-rendering="crispEdges"><path d={path} /></svg>
  {/await}
</div>

<style>
  /* Scanners want dark on light, so it keeps these colours in both themes. */
  div {
    width: 216px;
    height: 216px;
    border-radius: var(--r-panel);
    background: #fff;
    box-shadow: 0 0 0 1px var(--line);
    overflow: hidden;
  }
  path {
    fill: #12201a;
  }
</style>
