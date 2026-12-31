<script lang="ts">
  import type { Node } from '$lib/api'
  import { fmt, t } from '$lib/i18n'
  import { freeMemory } from '$lib/server/limits'
  import { fits, systemNames } from '$lib/server/systems'

  /** Which machine the server goes to. */
  interface Props {
    nodes: Node[]
    /** What the game runs on. */
    systems: string[]
    /** Where it goes when nobody chooses. */
    automatic?: Node
    /** "" is automatic. */
    value: string
    error?: string
  }
  let { nodes, systems, automatic, value = $bindable(), error }: Props = $props()
  const name = $props.id()

  const free = (node: Node) => {
    if (!fits(systems, node)) return t('create.needs', { systems: systemNames(systems) })
    if (!node.online) return t('nodes.offline')
    const memory = freeMemory(node)
    return Number.isFinite(memory) ? t('create.node.free', { memory: fmt.megabytes(memory) }) : t('nodes.online')
  }
</script>

{#snippet choice(id: string, title: string, text: string, disabled = false)}
  <label class={{ disabled }}>
    <input type="radio" {name} value={id} bind:group={value} {disabled} />
    <span class="dot"></span>
    <b class="clip">{title}</b>
    <small class="num">{text}</small>
  </label>
{/snippet}

<fieldset>
  <legend>{t('create.node')}</legend>
  <div>
    {@render choice('', t('create.automatic'), automatic ? t('create.node.auto', { node: automatic.name }) : '')}
    {#each nodes as node (node.id)}{@render choice(node.id, node.name, free(node), !node.online || !fits(systems, node))}{/each}
  </div>
  {#if error}<p role="alert">{error}</p>{/if}
</fieldset>

<style>
  legend {
    padding: 0;
    margin-bottom: 8px;
    font-weight: 600;
  }
  div {
    border: 1px solid var(--line);
    border-radius: var(--r-control);
    overflow: hidden;
  }
  label {
    display: grid;
    grid-template-columns: 18px minmax(max-content, auto) minmax(0, 1fr);
    align-items: center;
    gap: 12px;
    min-height: 44px;
    padding: 6px 14px;
    cursor: pointer;
  }
  label + label {
    border-top: 1px solid var(--line);
  }
  label:hover:not(.disabled) {
    background: var(--raised);
  }
  .disabled {
    color: var(--ink-3);
    cursor: not-allowed;
  }
  input {
    position: absolute;
    opacity: 0;
  }
  .dot {
    width: 18px;
    height: 18px;
    border-radius: 50%;
    box-shadow: inset 0 0 0 1.5px var(--edge);
    background: var(--raised);
  }
  input:checked + .dot {
    background: var(--on-gold);
    box-shadow: inset 0 0 0 5.5px var(--gold);
  }
  input:focus-visible + .dot {
    outline: 2px solid var(--gold-ink);
    outline-offset: 2px;
  }
  b {
    font-weight: 600;
  }
  small {
    font-size: var(--t-13);
    color: var(--ink-2);
    text-align: right;
  }
  p {
    margin-top: 6px;
    font-size: var(--t-13);
    color: var(--bad);
  }
</style>
