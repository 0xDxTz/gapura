<script lang="ts">
  import { ApiError } from '$lib/api'
  import { Form } from '$lib/form.svelte'
  import { t } from '$lib/i18n'
  import { session } from '$lib/live/session.svelte'
  import Button from '$ui/Button.svelte'
  import Field from '$ui/Field.svelte'
  import FormError from '$ui/FormError.svelte'
  import PasswordInput from '$ui/PasswordInput.svelte'
  import TextInput from '$ui/TextInput.svelte'
  import GatePage from '../frame/GatePage.svelte'

  let login = $state('')
  let password = $state('')
  let code = $state('')
  let step = $state<'password' | 'code'>('password')
  /** Six digits from the app, or one of the recovery codes. */
  let recovery = $state(false)
  const form = new Form()

  const signIn = form.submit(async () => {
    try {
      await session.login({ login, password, totp: step === 'code' ? code.replace(/\s/g, '') : undefined })
    } catch (e) {
      if (!(e instanceof ApiError) || e.code !== 'totp_required') throw e
      // The first time this is the question, after that it is a wrong code.
      if (step === 'code') {
        code = ''
        throw new ApiError(e.status, e.code, '', { totp: e.message })
      }
      step = 'code'
    }
  })

  function back() {
    step = 'password'
    code = ''
    form.reset()
  }
</script>

{#if step === 'password'}
  <GatePage title={t('signin.title')} text={session.expired ? t('signin.expired') : undefined}>
    <form novalidate onsubmit={signIn}>
      <Field label={t('signin.login')} error={form.fields.login}>
        <TextInput
          bind:value={login}
          name="username"
          autocomplete="username"
          autocapitalize="off"
          spellcheck={false}
          required
          autofocus
        />
      </Field>
      <Field label={t('signin.password')} error={form.fields.password}>
        <PasswordInput bind:value={password} name="password" autocomplete="current-password" required />
      </Field>
      <FormError message={form.message} />
      <Button type="submit" variant="primary" wide busy={form.busy}>{t('signin.submit')}</Button>
    </form>
  </GatePage>
{:else}
  <GatePage title={t('signin.code.title')} text={t(recovery ? 'signin.recovery.text' : 'signin.code.text')}>
    <form novalidate onsubmit={signIn}>
      {#key recovery}
        <Field label={t(recovery ? 'signin.recovery' : 'signin.code')} error={form.fields.totp}>
          <TextInput
            bind:value={code}
            mono
            name="totp"
            autocomplete="one-time-code"
            inputmode={recovery ? 'text' : 'numeric'}
            autocapitalize="off"
            spellcheck={false}
            required
            autofocus
          />
        </Field>
      {/key}
      <FormError message={form.message} />
      <Button type="submit" variant="primary" wide busy={form.busy}>{t('signin.submit')}</Button>
      <div class="links">
        <button type="button" onclick={() => ((recovery = !recovery), (code = ''), form.reset())}>
          {t(recovery ? 'signin.use_code' : 'signin.use_recovery')}
        </button>
        <button type="button" onclick={back}>{t('signin.back')}</button>
      </div>
    </form>
  </GatePage>
{/if}

<style>
  form {
    display: grid;
    gap: 18px;
    margin-top: 28px;
  }
  .links {
    display: flex;
    justify-content: space-between;
    gap: 16px;
  }
  .links button {
    min-height: 32px;
    font-weight: 600;
    font-size: var(--t-13);
    color: var(--gold-ink);
  }
  .links button:hover {
    text-decoration: underline;
    text-underline-offset: 0.2em;
  }
</style>
