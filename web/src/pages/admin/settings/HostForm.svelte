<script lang="ts">
  import { api, type DatabaseHost } from '$lib/api'
  import { Form } from '$lib/form.svelte'
  import { t } from '$lib/i18n'
  import { toasts } from '$lib/toasts.svelte'
  import Button from '$ui/Button.svelte'
  import Dialog from '$ui/Dialog.svelte'
  import Field from '$ui/Field.svelte'
  import Fold from '$ui/Fold.svelte'
  import FormError from '$ui/FormError.svelte'
  import NumberInput from '$ui/NumberInput.svelte'
  import PasswordInput from '$ui/PasswordInput.svelte'
  import TextInput from '$ui/TextInput.svelte'
  import { untrack } from 'svelte'
  import Code from '../templates/Code.svelte'
  import { newPassword } from '../users/password'

  /** Adds or changes a MySQL or MariaDB server. Mounted while it is open. */
  let { host, onclose, onsaved }: { host?: DatabaseHost; onclose: () => void; onsaved: () => void } = $props()
  const id = $props.id()

  const start = untrack(() => host)
  let name = $state(start?.name ?? '')
  let address = $state(start?.host ?? '')
  let port = $state<number | null>(start?.port ?? 3306)
  let username = $state(start?.username ?? 'gapura')
  // Made up here and written into the SQL below, so that there is nothing to invent or to type twice.
  let password = $state(start ? '' : newPassword())
  let publicHost = $state(start?.public_host ?? '')
  let max = $state<number | null>(start?.max_databases || null)
  let more = $state(!!start?.public_host || !!start?.max_databases)

  const quote = (text: string) => `'${text.replace(/\\/g, '\\\\').replace(/'/g, "''")}'`
  const sql = $derived(
    `CREATE USER ${quote(username || 'gapura')}@'%' IDENTIFIED BY ${quote(password)};\nGRANT ALL PRIVILEGES ON *.* TO ${quote(username || 'gapura')}@'%' WITH GRANT OPTION;`,
  )

  const form = new Form()
  const save = form.submit(async () => {
    const values = { name, host: address, port: port ?? 3306, username, password: password || undefined, public_host: publicHost, max_databases: max ?? 0 }
    if (host) await api.databaseHosts.update(host.id, values)
    else await api.databaseHosts.create(values)
    toasts.ok(t('dbhosts.saved'))
    onsaved()
    onclose()
  })
  $effect(() => {
    if (form.fields.public_host || form.fields.max_databases) more = true
  })
</script>

<Dialog open title={t(host ? 'dbhosts.edit' : 'dbhosts.add')} width={600} locked={form.busy} {onclose}>
  <form novalidate {id} onsubmit={save}>
    <Field label={t('nodes.name')} error={form.fields.name}>
      <TextInput bind:value={name} autofocus={!host} autocomplete="off" placeholder={t('dbhosts.name.hint')} />
    </Field>
    <div class="address">
      <Field label={t('webhooks.url')} hint={t('dbhosts.host.hint')} error={form.fields.host}>
        <TextInput bind:value={address} mono autocomplete="off" autocapitalize="off" spellcheck={false} placeholder="10.0.0.5" />
      </Field>
      <Field label={t('dbhosts.port')} error={form.fields.port}><NumberInput bind:value={port} min={1} max={65535} /></Field>
    </div>
    <div class="pair">
      <Field label={t('setup.username')} error={form.fields.username}>
        <TextInput bind:value={username} mono autocomplete="off" autocapitalize="off" spellcheck={false} />
      </Field>
      <Field label={t('setup.password')} hint={host ? t('dbhosts.password.kept') : t('dbhosts.password.made')} error={form.fields.password}>
        <PasswordInput bind:value={password} autocomplete="off" placeholder={host ? '••••••••••••' : ''} />
      </Field>
    </div>
    {#if !host || password}
      <div class="sql">
        <p>{t('dbhosts.sql')}</p>
        <Code text={sql} />
        <p>{t('dbhosts.sql.reach')}</p>
      </div>
    {/if}
    <Fold title={t('dbhosts.more')} text={t('dbhosts.more.text')} bind:open={more}>
      <div class="pair">
        <Field label={t('dbhosts.public')} hint={t('dbhosts.public.hint')} error={form.fields.public_host}>
          <TextInput bind:value={publicHost} mono autocomplete="off" autocapitalize="off" spellcheck={false} placeholder={address} />
        </Field>
        <Field label={t('dbhosts.max')} error={form.fields.max_databases}>
          <NumberInput bind:value={max} min={0} step={1} placeholder={t('limits.none')} />
        </Field>
      </div>
    </Fold>
    <FormError message={form.message} />
  </form>
  {#snippet actions()}
    <Button onclick={onclose} disabled={form.busy}>{t('ui.cancel')}</Button>
    <Button type="submit" form={id} variant="primary" busy={form.busy}>{t(host ? 'dbhosts.save' : 'dbhosts.add.save')}</Button>
  {/snippet}
</Dialog>

<style>
  form {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 18px;
  }
  .address {
    display: grid;
    grid-template-columns: minmax(0, 1fr) 110px;
    gap: 16px;
  }
  .pair {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(200px, 100%), 1fr));
    gap: 18px 16px;
  }
  .sql {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 8px;
  }
  p {
    font-size: var(--t-13);
    color: var(--ink-2);
  }
</style>
