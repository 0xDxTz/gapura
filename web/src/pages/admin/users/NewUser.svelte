<script lang="ts">
  import { api, type PasswordLink, type Quota, type User } from '$lib/api'
  import { Form } from '$lib/form.svelte'
  import { t } from '$lib/i18n'
  import Button from '$ui/Button.svelte'
  import Dialog from '$ui/Dialog.svelte'
  import Field from '$ui/Field.svelte'
  import FormError from '$ui/FormError.svelte'
  import Segmented from '$ui/Segmented.svelte'
  import TextInput from '$ui/TextInput.svelte'
  import { href, router } from '$lib/router/router.svelte'
  import Choices from '$ui/Choices.svelte'
  import Handover from './Handover.svelte'
  import LinkHandover from './LinkHandover.svelte'
  import PasswordField from './PasswordField.svelte'
  import { newPassword } from './password'
  import QuotaFields from './QuotaFields.svelte'

  /** Makes an account and ends with what to send to its person. Mounted while it is open. */
  let { onclose, onmade }: { onclose: () => void; onmade: (user: User) => void } = $props()
  const id = $props.id()

  let username = $state('')
  let email = $state('')
  /** With a link the person chooses the password, and nobody else ever knows it. */
  let way = $state<'link' | 'password'>('link')
  let password = $state(newPassword())
  let role = $state<'user' | 'admin'>('user')
  let quota = $state.raw<Quota>({ servers: 1, memory_mb: 4096, cpu_percent: 200, disk_mb: 20480, databases: 0 })
  let made = $state.raw<User | null>(null)
  let link = $state.raw<PasswordLink | null>(null)

  const form = new Form()
  const create = form.submit(async () => {
    const none = { servers: 0, memory_mb: 0, cpu_percent: 0, disk_mb: 0, databases: 0 }
    // Even with a link the account starts with a password, one that is shown to nobody.
    const first = way === 'link' ? newPassword() + newPassword() : password
    made = await api.users.create({ username, email, password: first, role, quota: role === 'admin' ? none : quota })
    onmade(made)
    if (way === 'link') await makeLink()
  })
  async function makeLink() {
    link = await api.users.passwordLink(made!.id)
  }
</script>

<Dialog open title={made ? t(way === 'link' ? 'users.made.link' : 'users.made', { name: made.username }) : t('users.create')} width={520} locked={form.busy} {onclose}>
  {#if made}
    {#if way === 'password'}
      <Handover username={made.username} {password} />
    {:else if link}
      <LinkHandover username={made.username} {link} />
    {:else}
      <!-- The account exists, only its link does not. -->
      <div class="stack">
        <FormError message={form.message || t('users.link.failed')} />
        <div><Button busy={form.busy} onclick={form.submit(makeLink)}>{t('users.link.again')}</Button></div>
      </div>
    {/if}
  {:else}
    <form novalidate {id} class="stack" onsubmit={create}>
      <Field label={t('setup.username')} error={form.fields.username}>
        <TextInput bind:value={username} autofocus autocomplete="off" autocapitalize="off" spellcheck={false} />
      </Field>
      <Field label={t('setup.email')} error={form.fields.email}>
        <TextInput bind:value={email} type="email" autocomplete="off" />
      </Field>
      <Choices
        label={t('users.password.first')}
        bind:value={way}
        options={[
          { value: 'link', label: t('users.way.link'), hint: t('users.way.link.text') },
          { value: 'password', label: t('users.way.password'), hint: t('users.way.password.text') },
        ]}
      />
      {#if way === 'password'}<PasswordField bind:value={password} error={form.fields.password} />{/if}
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
