<script lang="ts">
  import { api, ApiError } from '$lib/api'
  import { Form } from '$lib/form.svelte'
  import { t } from '$lib/i18n'
  import { router } from '$lib/router/router.svelte'
  import Button from '$ui/Button.svelte'
  import Field from '$ui/Field.svelte'
  import FormError from '$ui/FormError.svelte'
  import PasswordInput from '$ui/PasswordInput.svelte'
  import GatePage from '../frame/GatePage.svelte'

  /** Where a password link leads: one person chooses a password, once, and nobody else learns it. */
  const token = router.query.get('token') ?? ''

  let username = $state('')
  let password = $state('')
  let view = $state<'loading' | 'choose' | 'done' | 'dead' | 'failed'>('loading')
  let problem = $state('')

  async function load() {
    try {
      username = (await api.passwordLink(token)).username
      view = 'choose'
    } catch (e) {
      // Expired, used and mistyped look the same from here, and the remedy is the same too.
      const answered = e instanceof ApiError && e.status >= 400 && e.status < 500 && e.code !== 'rate_limited'
      view = answered ? 'dead' : 'failed'
      problem = e instanceof ApiError ? e.message : t('error.internal')
    }
  }
  void load()

  const form = new Form()
  const save = form.submit(async () => {
    await api.usePasswordLink({ token, password })
    view = 'done'
  })
  // A full load: the browser may still hold a session that has just ended.
  const signIn = () => location.assign(router.home)
</script>

<svelte:head><title>{t('password.title')}</title></svelte:head>

{#if view === 'choose'}
  <GatePage title={t('password.title')} text={t('password.text', { name: username })}>
    <form novalidate onsubmit={save}>
      <input class="sr" type="text" name="username" autocomplete="username" value={username} readonly tabindex="-1" aria-hidden="true" />
      <Field label={t('account.password.new')} hint={t('setup.password.hint')} error={form.fields.password}>
        <PasswordInput bind:value={password} name="password" autocomplete="new-password" autofocus required />
      </Field>
      <FormError message={form.message || (form.fields.token ?? '')} />
      <Button type="submit" variant="primary" wide busy={form.busy}>{t('password.save')}</Button>
    </form>
  </GatePage>
{:else if view === 'done'}
  <GatePage title={t('password.done')} text={t('password.done.text', { name: username })}>
    <div><Button variant="primary" wide onclick={signIn}>{t('signin.submit')}</Button></div>
  </GatePage>
{:else if view === 'dead'}
  <GatePage title={t('password.dead')} text={t('password.dead.text')}>
    <div><Button wide onclick={signIn}>{t('password.home')}</Button></div>
  </GatePage>
{:else if view === 'failed'}
  <GatePage title={t('password.title')}>
    <div>
      <FormError message={problem} />
      <Button wide onclick={() => ((view = 'loading'), void load())}>{t('ui.retry')}</Button>
    </div>
  </GatePage>
{/if}

<style>
  form,
  div {
    display: grid;
    gap: 18px;
    margin-top: 28px;
  }
</style>
