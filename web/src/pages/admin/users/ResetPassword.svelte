<script lang="ts">
  import { api, type User } from '$lib/api'
  import { Form } from '$lib/form.svelte'
  import { t } from '$lib/i18n'
  import Button from '$ui/Button.svelte'
  import Dialog from '$ui/Dialog.svelte'
  import FormError from '$ui/FormError.svelte'
  import Handover from './Handover.svelte'
  import PasswordField from './PasswordField.svelte'
  import { newPassword } from './password'

  /** Mounted while it is open. */
  let { user, onclose }: { user: User; onclose: () => void } = $props()
  const id = $props.id()
  let password = $state(newPassword())
  let done = $state(false)

  const form = new Form()
  const save = form.submit(async () => {
    await api.users.update(user.id, { password })
    done = true
  })
</script>

<Dialog open title={t('users.reset.title', { name: user.username })} locked={form.busy} {onclose}>
  {#if done}
    <Handover username={user.username} {password} />
  {:else}
    <form novalidate {id} onsubmit={save}>
      <p>{t('users.reset.text')}{#if user.totp_enabled}{' '}{t('users.reset.totp')}{/if}</p>
      <PasswordField bind:value={password} error={form.fields.password} />
      <FormError message={form.message} />
    </form>
  {/if}
  {#snippet actions()}
    {#if done}
      <Button variant="primary" onclick={onclose}>{t('ui.done')}</Button>
    {:else}
      <Button onclick={onclose} disabled={form.busy}>{t('ui.cancel')}</Button>
      <Button type="submit" form={id} variant="primary" busy={form.busy}>{t('users.reset')}</Button>
    {/if}
  {/snippet}
</Dialog>

<style>
  form {
    display: grid;
    gap: 18px;
  }
  p {
    color: var(--ink-2);
  }
</style>
