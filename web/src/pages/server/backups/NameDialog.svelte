<script lang="ts">
  import { Form } from '$lib/form.svelte'
  import { t } from '$lib/i18n'
  import Button from '$ui/Button.svelte'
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
    save: (name: string) => Promise<unknown>
    onclose: () => void
  }
  let { title, action, name = '', text, hint, placeholder, save, onclose }: Props = $props()

  // svelte-ignore state_referenced_locally
  let value = $state(name)
  const form = new Form()
  const id = $props.id()
</script>

<Dialog open {title} locked={form.busy} {onclose}>
  <form novalidate {id} onsubmit={form.submit(async () => { await save(value.trim()); onclose() })}>
    {#if text}<p>{text}</p>{/if}
    <Field label={t('backups.create.name')} {hint} error={form.fields.name}>
      <TextInput bind:value {placeholder} maxlength={64} autofocus autocomplete="off" />
    </Field>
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
