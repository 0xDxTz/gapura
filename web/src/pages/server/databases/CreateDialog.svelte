<script lang="ts">
  import type { CreateDatabaseRequest, Named } from '$lib/api'
  import { Form } from '$lib/form.svelte'
  import { t } from '$lib/i18n'
  import Button from '$ui/Button.svelte'
  import Dialog from '$ui/Dialog.svelte'
  import Field from '$ui/Field.svelte'
  import FormError from '$ui/FormError.svelte'
  import Select from '$ui/Select.svelte'
  import TextInput from '$ui/TextInput.svelte'

  /** A name, and where the database should be when there is a choice. */
  interface Props {
    hosts: readonly Named[]
    create: (r: CreateDatabaseRequest) => Promise<unknown>
    onclose: () => void
  }
  let { hosts, create, onclose }: Props = $props()

  let name = $state('')
  // svelte-ignore state_referenced_locally
  let host = $state(hosts[0]!.id)
  const form = new Form()
  const id = $props.id()

  const submit = form.submit(async () => {
    await create({ name: name.trim().toLowerCase(), host_id: hosts.length > 1 ? host : undefined })
    onclose()
  })
</script>

<Dialog open title={t('databases.create')} locked={form.busy} {onclose}>
  <form {id} onsubmit={submit}>
    <Field label={t('databases.name')} hint={t('databases.name.hint')} error={form.fields.name}>
      <TextInput mono bind:value={name} required maxlength={16} autofocus autocomplete="off" autocapitalize="off" spellcheck={false} />
    </Field>
    {#if hosts.length > 1}
      <Field label={t('databases.host')} error={form.fields.host_id}>
        <Select bind:value={host} options={hosts.map((h) => ({ value: h.id, label: h.name }))} />
      </Field>
    {/if}
    <FormError message={form.message} />
  </form>
  {#snippet actions()}
    <Button onclick={onclose} disabled={form.busy}>{t('ui.cancel')}</Button>
    <Button type="submit" form={id} variant="primary" busy={form.busy}>{t('databases.create')}</Button>
  {/snippet}
</Dialog>

<style>
  form {
    display: grid;
    gap: 16px;
  }
</style>
