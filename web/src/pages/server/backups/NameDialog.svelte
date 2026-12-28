<script lang="ts">
  import { Form } from '$lib/form.svelte'
  import { t } from '$lib/i18n'
  import Button from '$ui/Button.svelte'
  import Choices from '$ui/Choices.svelte'
  import Dialog from '$ui/Dialog.svelte'
  import Field from '$ui/Field.svelte'
  import FormError from '$ui/FormError.svelte'
  import TextInput from '$ui/TextInput.svelte'

  /** The name of a new or existing backup. */
  interface Props {
    title: string
    action: string
    name?: string
    text?: string
    hint?: string
    placeholder?: string
    /** Asks where to keep a new one, starting with this. The node's name is needed for that. */
    location?: { value: 'node' | 's3'; node: string }
    save: (name: string, location?: string) => Promise<unknown>
    onclose: () => void
  }
  let { title, action, name = '', text, hint, placeholder, location, save, onclose }: Props = $props()

  // svelte-ignore state_referenced_locally
  let value = $state(name)
  // svelte-ignore state_referenced_locally
  let where = $state(location?.value ?? 'node')
  const form = new Form()
  const id = $props.id()
</script>

<Dialog open {title} locked={form.busy} {onclose}>
  <form novalidate {id} onsubmit={form.submit(async () => { await save(value.trim(), location && where); onclose() })}>
    {#if text}<p>{text}</p>{/if}
    <Field label={t('backups.create.name')} {hint} error={form.fields.name}>
      <TextInput bind:value {placeholder} maxlength={64} autofocus autocomplete="off" />
    </Field>
    {#if location}
      <Choices
        label={t('backups.where')}
        bind:value={where}
        options={[
          { value: 'node', label: t('backups.where.node', { node: location.node }), hint: t('backups.where.node.hint') },
          { value: 's3', label: t('backups.where.s3'), hint: t('backups.where.s3.hint') },
        ]}
      />
    {/if}
    <FormError message={form.message} />
  </form>
  {#snippet actions()}
    <Button onclick={onclose} disabled={form.busy}>{t('ui.cancel')}</Button>
    <Button type="submit" form={id} variant="primary" busy={form.busy}>{action}</Button>
  {/snippet}
</Dialog>

<style>
  form {
    display: grid;
    gap: 16px;
  }
  p {
    color: var(--ink-2);
  }
</style>
