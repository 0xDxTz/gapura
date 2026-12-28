<script lang="ts">
  import type { HTMLInputAttributes } from 'svelte/elements'

  /**
   * Picks one of a few sensible values, evenly spaced however far apart they
   * are. Put it beside an input that takes any value; the handle then stands
   * at the nearest stop.
   */
  interface Props extends Omit<HTMLInputAttributes, 'value' | 'type' | 'min' | 'max' | 'step'> {
    /** Read aloud. */
    label: string
    value: number
    /** Ascending. */
    stops: readonly number[]
    /** What a stop is called: "4 GB". */
    text: (value: number) => string
    /** Draws a notch at this value. */
    mark?: number
    onpick: (value: number) => void
  }
  let { label, value, stops, text, mark, onpick, ...rest }: Props = $props()

  const nearest = (wanted: number) =>
    stops.reduce((best, stop, i) => (Math.abs(stop - wanted) < Math.abs(stops[best]! - wanted) ? i : best), 0)
  const last = $derived(Math.max(1, stops.length - 1))
  const at = $derived(nearest(value))
</script>

<div style:--at={at / last} style:--mark={mark === undefined ? undefined : nearest(mark) / last}>
  {#if mark !== undefined}<i></i>{/if}
  <input
    {...rest}
    type="range"
    min="0"
    max={last}
    aria-label={label}
    aria-valuetext={text(value)}
    disabled={rest.disabled || stops.length < 2}
    value={at}
    oninput={(e) => onpick(stops[Number(e.currentTarget.value)]!)}
  />
</div>

<style>
  div {
    --knob: 20px;
    position: relative;
    display: flex;
    align-items: center;
    height: var(--control);
  }
  input {
    position: relative;
    appearance: none;
    width: 100%;
    height: 100%;
    margin: 0;
    background: none;
    cursor: pointer;
    outline: none;
  }
  input::-webkit-slider-runnable-track {
    height: 4px;
    border-radius: 2px;
    background: linear-gradient(to right, var(--ink-2) var(--fill), var(--press) var(--fill));
  }
  input::-moz-range-track {
    height: 4px;
    border-radius: 2px;
    background: var(--press);
  }
  input::-moz-range-progress {
    height: 4px;
    border-radius: 2px;
    background: var(--ink-2);
  }
  input {
    --fill: calc(var(--knob) / 2 + (100% - var(--knob)) * var(--at));
  }
  input::-webkit-slider-thumb {
    appearance: none;
    width: var(--knob);
    height: var(--knob);
    margin-top: calc((var(--knob) - 4px) / -2);
    border: 5px solid var(--ink);
    border-radius: 50%;
    background: var(--surface);
  }
  input::-moz-range-thumb {
    box-sizing: border-box;
    width: var(--knob);
    height: var(--knob);
    border: 5px solid var(--ink);
    border-radius: 50%;
    background: var(--surface);
  }
  input:focus-visible::-webkit-slider-thumb {
    outline: 2px solid var(--gold-ink);
    outline-offset: 2px;
  }
  input:focus-visible::-moz-range-thumb {
    outline: 2px solid var(--gold-ink);
    outline-offset: 2px;
  }
  input:disabled {
    cursor: not-allowed;
    opacity: 0.5;
  }
  /* The notch for the recommended value, just under the track. */
  i {
    position: absolute;
    left: calc(var(--knob) / 2 + (100% - var(--knob)) * var(--mark) - 1px);
    top: calc(50% + 5px);
    width: 2px;
    height: 6px;
    border-radius: 1px;
    background: var(--ink-3);
  }
  @media (pointer: coarse) {
    div {
      --knob: 26px;
    }
  }
</style>
