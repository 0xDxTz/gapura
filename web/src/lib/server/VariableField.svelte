<script lang="ts">
  import type { Variable } from '$lib/api'
  import { i18n } from '$lib/i18n'
  import Checkbox from '$ui/Checkbox.svelte'
  import Field from '$ui/Field.svelte'
  import NumberInput from '$ui/NumberInput.svelte'
  import PasswordInput from '$ui/PasswordInput.svelte'
  import Select from '$ui/Select.svelte'
  import TextInput from '$ui/TextInput.svelte'

  /** The right control for a template's variable. Values are strings, as the API has them. */
  interface Props {
    variable: Variable
    value: string
    error?: string
    /** Behind the label. */
    note?: string
    disabled?: boolean
  }
  let { variable, value = $bindable(), error, note, disabled = false }: Props = $props()

  const id = $props.id()
  const on = $derived(/^(true|1|on|yes)$/i.test(value))
</script>

{#if variable.type === 'bool'}
  <div class="check">
    <Checkbox
      bind:checked={() => on, (v) => (value = String(v))}
      label={i18n.game(variable.name)}
      hint={i18n.game(variable.description ?? '')}
      {disabled}
      aria-invalid={!!error || undefined}
      aria-describedby={error ? `${id}-error` : undefined}
    />
    {#if error}<p id="{id}-error" role="alert">{error}</p>{/if}
  </div>
{:else}
  <Field label={i18n.game(variable.name)} hint={i18n.game(variable.description ?? '')} {error} {note}>
    {#if variable.type === 'int'}
      <NumberInput
        min={variable.min}
        max={variable.max}
        step={1}
        {disabled}
        bind:value={() => (value === '' ? null : Number(value)), (v) => (value = v === null ? '' : String(v))}
      />
    {:else if variable.type === 'select'}
      <Select bind:value options={(variable.options ?? []).map((o) => ({ value: o, label: i18n.game(variable.labels?.[o] ?? o) }))} {disabled} />
    {:else if variable.type === 'secret'}
      <PasswordInput bind:value autocomplete="off" {disabled} />
    {:else}
      <TextInput bind:value autocomplete="off" spellcheck={false} {disabled} />
    {/if}
  </Field>
{/if}

<style>
  p {
    margin-left: 28px;
    font-size: var(--t-13);
    color: var(--bad);
  }
</style>
