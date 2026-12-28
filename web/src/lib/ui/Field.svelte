<script lang="ts">
  import type { Snippet } from 'svelte'
  import { provideField } from './field'

  interface Props {
    label: string
    hint?: string
    /** Usually form.fields.name; replaces the hint. */
    error?: string
    /** Shown behind the label, e.g. "Optional". */
    note?: string
    children: Snippet
  }
  let { label, hint, error, note, children }: Props = $props()

  const id = $props.id()
  provideField({
    id,
    get describedby() {
      return error || hint ? `${id}-help` : undefined
    },
    get invalid() {
      return !!error
    },
  })
</script>

<div class="field">
  <label for={id}>{label}{#if note}<span class="note">{note}</span>{/if}</label>
  {@render children()}
  {#if error}
    <p id="{id}-help" class="error" role="alert">{error}</p>
  {:else if hint}
    <p id="{id}-help">{hint}</p>
  {/if}
</div>

<style>
  .field {
    display: grid;
    align-content: start;
    gap: 6px;
    min-width: 0;
  }
  label {
    font-weight: 600;
    font-size: var(--t-13);
  }
  .note {
    margin-left: 8px;
    font-weight: 400;
    color: var(--ink-3);
  }
  p {
    font-size: var(--t-13);
    color: var(--ink-2);
  }
  .error {
    color: var(--bad);
  }
</style>
