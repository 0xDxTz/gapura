<script lang="ts">
  import { api, type Quota, type User } from '$lib/api'
  import { Form } from '$lib/form.svelte'
  import { t } from '$lib/i18n'
  import Button from '$ui/Button.svelte'
  import Dialog from '$ui/Dialog.svelte'
  import Field from '$ui/Field.svelte'
  import FormError from '$ui/FormError.svelte'
  import Segmented from '$ui/Segmented.svelte'
  import TextInput from '$ui/TextInput.svelte'
  import { href, router } from '$lib/router/router.svelte'
  import Handover from './Handover.svelte'
  import PasswordField from './PasswordField.svelte'
  import { newPassword } from './password'
  import QuotaFields from './QuotaFields.svelte'

  /** Makes an account and ends with what to send to its person. Mounted while it is open. */
  let { onclose, onmade }: { onclose: () => void; onmade: (user: User) => void } = $props()
  const id = $props.id()

  let username = $state('')
  let email = $state('')
  let password = $state(newPassword())
  let role = $state<'user' | 'admin'>('user')
  let quota = $state.raw<Quota>({ servers: 1, memory_mb: 4096, cpu_percent: 200, disk_mb: 20480, databases: 0 })
  let made = $state.raw<User | null>(null)

  const form = new Form()
  const create = form.submit(async () => {
    const none = { servers: 0, memory_mb: 0, cpu_percent: 0, disk_mb: 0, databases: 0 }
    made = await api.users.create({ username, email, password, role, quota: role === 'admin' ? none : quota })
    onmade(made)
  })
</script>

<Dialog open title={made ? t('users.made', { name: made.username }) : t('users.create')} width={520} locked={form.busy} {onclose}>
  {#if made}
    <Handover username={made.username} {password} />
  {:else}
    <form novalidate {id} class="stack" onsubmit={create}>
      <Field label={t('setup.username')} error={form.fields.username}>
        <TextInput bind:value={username} autofocus autocomplete="off" autocapitalize="off" spellcheck={false} />
      </Field>
      <Field label={t('setup.email')} error={form.fields.email}>
        <TextInput bind:value={email} type="email" autocomplete="off" />
      </Field>
      <PasswordField bind:value={password} error={form.fields.password} />
      <div class="role">
        <b>{t('users.role')}</b>
        <Segmented
          label={t('users.role')}
          bind:value={role}
          options={[
            { value: 'user', label: t('users.user') },
            { value: 'admin', label: t('user.admin') },
          ]}
        />
        <p>{t(role === 'admin' ? 'users.role.admin' : 'users.role.user')}</p>
      </div>
      {#if role === 'user'}<QuotaFields bind:quota error={form.fields.quota} />{/if}
      <FormError message={form.message} />
    </form>
  {/if}
  {#snippet actions()}
    {#if made}
      <Button onclick={() => void router.go(href('admin.user', { id: made!.id }))}>{t('users.open')}</Button>
      <Button variant="primary" onclick={onclose}>{t('ui.done')}</Button>
    {:else}
      <Button onclick={onclose} disabled={form.busy}>{t('ui.cancel')}</Button>
      <Button type="submit" form={id} variant="primary" busy={form.busy}>{t('users.create')}</Button>
    {/if}
  {/snippet}
</Dialog>

<style>
  .stack {
    display: grid;
    gap: 18px;
  }
  .role {
    display: grid;
    gap: 6px;
  }
  b {
    font-weight: 600;
    font-size: var(--t-13);
  }
  p {
    font-size: var(--t-13);
    color: var(--ink-2);
  }
</style>
