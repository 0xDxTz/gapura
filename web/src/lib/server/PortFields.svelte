<script lang="ts">
  import type { Port } from '$lib/api'
  import { t } from '$lib/i18n'
  import Field from '$ui/Field.svelte'
  import NumberInput from '$ui/NumberInput.svelte'
  import TextInput from '$ui/TextInput.svelte'

  /** The ports of a server. Those the game derives from the first one are shown, not asked for. */
  interface Props {
    /** The template's; the first is the primary one. */
    ports: readonly Port[]
    /** By port name; null is automatic. */
    values: Record<string, number | null>
    /** form.fields, with keys such as "ports.game". */
    errors?: Record<string, string>
    disabled?: boolean
  }
  let { ports, values = $bindable(), errors = {}, disabled = false }: Props = $props()

  const primary = $derived(ports[0])
  const following = (port: Port) => {
    const base = primary && values[primary.name]
    return base ? String(base + port.offset!) : t('ports.derived', { port: primary?.name ?? '', n: String(port.offset) })
  }
</script>

<div>
  {#each ports as port (port.name)}
    <Field
      label={port.name}
      note={port.protocol === 'both' ? 'TCP + UDP' : port.protocol.toUpperCase()}
      hint={port.offset ? t('ports.derived.text', { port: primary?.name ?? '' }) : undefined}
      error={errors[`ports.${port.name}`]}
    >
      {#if port.offset}
        <TextInput value={following(port)} disabled />
      {:else}
        <NumberInput
          bind:value={() => values[port.name] ?? null, (v) => (values = { ...values, [port.name]: v })}
          min={1}
          max={65535}
          placeholder={t('create.automatic')}
          {disabled}
        />
      {/if}
    </Field>
  {/each}
</div>

<style>
  div {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(240px, 100%), 1fr));
    align-items: start;
    gap: 18px 24px;
  }
</style>
