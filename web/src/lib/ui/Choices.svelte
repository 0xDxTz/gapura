<script lang="ts" generics="V extends string">
  interface Props {
    /** Read aloud as the group's name. */
    label: string
    value: V
    options: readonly { value: V; label: string; hint?: string; danger?: boolean }[]
  }
  /** One of a few options that need a sentence each. Without sentences use Segmented or Select. */
  let { label, value = $bindable(), options }: Props = $props()
  const name = $props.id()
</script>

<div role="radiogroup" aria-label={label}>
  {#each options as option (option.value)}
    <label class={{ danger: option.danger }}>
      <input type="radio" {name} value={option.value} bind:group={value} />
      <i></i>
      <span><b>{option.label}</b>{#if option.hint}<small>{option.hint}</small>{/if}</span>
    </label>
  {/each}
</div>

<style>
  div {
    border: 1px solid var(--line);
    border-radius: var(--r-control);
  }
  label {
    position: relative;
    display: grid;
    grid-template-columns: 18px minmax(0, 1fr);
    gap: 12px;
    padding: 12px 14px;
    cursor: pointer;
  }
  label + label {
    border-top: 1px solid var(--line);
  }
  label:first-child {
    border-radius: 7px 7px 0 0;
  }
  label:last-child {
    border-radius: 0 0 7px 7px;
  }
  label:has(:checked) {
    background: var(--raised);
  }
  label:has(:focus-visible) {
    outline: 2px solid var(--gold-ink);
    outline-offset: -1px;
  }
  input {
    position: absolute;
    opacity: 0;
  }
  i {
    width: 18px;
    height: 18px;
    margin-top: 1px;
    border-radius: 50%;
    background: var(--raised);
    box-shadow: inset 0 0 0 1.5px var(--edge);
  }
  :checked + i {
    background: var(--on-gold);
    box-shadow: inset 0 0 0 5.5px var(--gold);
  }
  .danger :checked + i {
    background: #fff;
    box-shadow: inset 0 0 0 5.5px var(--bad-fill);
  }
  b {
    font-weight: 600;
  }
  small {
    display: block;
    font-size: var(--t-13);
    color: var(--ink-2);
  }
</style>
