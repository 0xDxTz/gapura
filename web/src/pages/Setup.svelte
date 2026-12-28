<script lang="ts">
  import { Form } from '$lib/form.svelte'
  import { t } from '$lib/i18n'
  import { session } from '$lib/live/session.svelte'
  import Button from '$ui/Button.svelte'
  import Field from '$ui/Field.svelte'
  import FormError from '$ui/FormError.svelte'
  import PasswordInput from '$ui/PasswordInput.svelte'
  import TextInput from '$ui/TextInput.svelte'
  import GatePage from '../frame/GatePage.svelte'

  // The code may come with the link that the log prints.
  let token = $state(new URLSearchParams(location.search).get('token') ?? '')
  let username = $state('')
  let email = $state('')
  let password = $state('')
  const form = new Form()

  const create = form.submit(async () => {
    await session.setup({ token: token.trim(), username: username.trim(), email: email.trim(), password })
    history.replaceState(history.state, '', location.pathname)
  })
</script>

<GatePage title={t('setup.title', { brand: session.brand })} text={t('setup.text')}>
  <form novalidate onsubmit={create}>
    <Field label={t('setup.token')} hint={t('setup.token.hint')} error={form.fields.token}>
      <TextInput bind:value={token} mono autocomplete="off" autocapitalize="off" spellcheck={false} required autofocus={!token} />
    </Field>
    <Field label={t('setup.username')} error={form.fields.username}>
      <TextInput bind:value={username} name="username" autocomplete="username" autocapitalize="off" spellcheck={false} required />
    </Field>
    <Field label={t('setup.email')} error={form.fields.email}>
      <TextInput bind:value={email} type="email" name="email" autocomplete="email" required />
    </Field>
    <Field label={t('setup.password')} hint={t('setup.password.hint')} error={form.fields.password}>
      <PasswordInput bind:value={password} name="new-password" autocomplete="new-password" required />
    </Field>
    <FormError message={form.message} />
    <Button type="submit" variant="primary" wide busy={form.busy}>{t('setup.submit')}</Button>
  </form>
</GatePage>

<style>
  form {
    display: grid;
    gap: 18px;
    margin-top: 28px;
  }
</style>
