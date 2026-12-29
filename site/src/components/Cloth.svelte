<script lang="ts">
  import { emblemSpec } from '$lib/emblem'
  import Emblem from '$lib/ui/Emblem.svelte'
  import type { Copy } from '../i18n'

  /** Type a name, get its cloth. The emblem is the one the panel draws, from the same code. */
  let { t, games }: { t: Copy['emblem']; games: { id: string; name: string; color: string }[] } = $props()

  // svelte-ignore state_referenced_locally: only the starting values
  let name = $state(t.initial)
  // svelte-ignore state_referenced_locally
  let game = $state(games[0]!.id)
  const color = $derived(games.find((g) => g.id === game)!.color)
  const seed = $derived(name.trim() || t.initial)
  const motif = $derived(emblemSpec(seed).motif)
</script>

<div class="cloth"><Emblem {seed} {color} kind="band" /></div>
<div class="wrap">
  <div class="stone">
    <h2>{t.title}</h2>
    <p>{t.text}</p>
    <div class="result">
      <Emblem {seed} {color} size={112} />
      <p class="motif" aria-live="polite"><b>{motif.charAt(0).toUpperCase() + motif.slice(1)}</b> {t.motifs[motif]}</p>
    </div>
    <div class="needs-js fields">
      <label>{t.label}<input bind:value={name} onfocus={(e) => e.currentTarget.select()} maxlength="40" autocomplete="off" spellcheck="false" /></label>
      <label>{t.game}<select bind:value={game}>{#each games as g (g.id)}<option value={g.id}>{g.name}</option>{/each}</select></label>
    </div>
    <p class="fine">{t.note}</p>
  </div>
</div>

<style>
  /* Twice the size it has in the panel: here it is the thing to look at. */
  .cloth {
    position: absolute;
    top: 0;
    left: 0;
    width: 50%;
    height: 50%;
    transform: scale(2);
    transform-origin: 0 0;
  }
  .wrap {
    position: relative;
  }
  /* Plain stone, its edge stepping down over the cloth like the side of the gate. */
  .stone {
    --step: clamp(16px, 3.4vw, 48px);
    --rise: clamp(28px, 4vw, 56px);
    display: grid;
    gap: 20px;
    width: min(100vw, 640px + var(--margin));
    margin-top: clamp(140px, 14vw, 220px);
    margin-left: calc(-1 * var(--margin));
    padding: clamp(40px, 5vw, 72px) max(var(--side), 2.4 * var(--step)) clamp(40px, 5vw, 72px) var(--margin);
    background: var(--bg);
    clip-path: polygon(
      0 0,
      calc(100% - 3 * var(--step)) 0,
      calc(100% - 3 * var(--step)) var(--rise),
      calc(100% - 2 * var(--step)) var(--rise),
      calc(100% - 2 * var(--step)) calc(2 * var(--rise)),
      calc(100% - var(--step)) calc(2 * var(--rise)),
      calc(100% - var(--step)) calc(3.4 * var(--rise)),
      100% calc(3.4 * var(--rise)),
      100% 100%,
      0 100%
    );
  }
  h2 {
    max-width: 13ch;
    font-size: clamp(1.75rem, 1.3rem + 1.7vw, 2.75rem);
  }
  p {
    color: var(--ink-2);
  }
  .result {
    display: flex;
    align-items: center;
    gap: 24px;
    margin-block: 8px;
  }
  .result :global(svg) {
    flex: none;
  }
  .motif b {
    display: block;
    font-size: var(--h3);
    font-weight: 650;
    letter-spacing: -0.018em;
    color: var(--ink);
  }
  .fields {
    display: flex;
    flex-wrap: wrap;
    gap: 16px;
  }
  label {
    display: grid;
    flex: 1 1 200px;
    gap: 6px;
    font-size: var(--small);
    font-weight: 600;
  }
  input,
  select {
    width: 100%;
    height: 48px;
    padding: 0 14px;
    border: 1px solid var(--edge);
    border-radius: var(--r-control);
    background: var(--surface);
    font-size: 1.0625rem;
    font-weight: 500;
  }
</style>
