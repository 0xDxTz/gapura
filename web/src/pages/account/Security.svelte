<script lang="ts">
  import { api } from '$lib/api'
  import { Form } from '$lib/form.svelte'
  import { t } from '$lib/i18n'
  import { toasts } from '$lib/toasts.svelte'
  import Button from '$ui/Button.svelte'
  import Field from '$ui/Field.svelte'
  import FormError from '$ui/FormError.svelte'
  import Panel from '$ui/Panel.svelte'
  import PasswordInput from '$ui/PasswordInput.svelte'
  import Head from './Head.svelte'
  import Sessions from './Sessions.svelte'
  import TwoStep from './TwoStep.svelte'
  import { session } from '$lib/live/session.svelte'

  let current = $state('')
  let next = $state('')
  let sessions = $state<ReturnType<typeof Sessions>>()

  const form = new Form()
  const change = form.submit(async () => {
    await api.account.password({ current, new: next })
    current = next = ''
    toasts.ok(t('account.password.changed'))
    void sessions?.load() // the others have just ended
  })
</script>

<Head />

<div class="pair">
  <form novalidate onsubmit={change}>
    <Panel title={t('setup.password')} text={t('account.password.text')}>
      <div class="fields">
        <!-- For password managers, which file a password under the name beside it. -->
        <input class="sr" type="text" autocomplete="username" value={session.user!.username} readonly tabindex="-1" aria-hidden="true" />
        <Field label={t('account.password.current')} error={form.fields.current}>
          <PasswordInput bind:value={current} autocomplete="current-password" required />
        </Field>
        <Field label={t('account.password.new')} hint={t('setup.password.hint')} error={form.fields.new}>
          <PasswordInput bind:value={next} autocomplete="new-password" required />
        </Field>
        <FormError message={form.message} />
      </div>
      {#snippet footer()}<Button type="submit" busy={form.busy} disabled={!current || !next}>{t('account.password.change')}</Button>{/snippet}
    </Panel>
  </form>
  <TwoStep />
</div>

<Sessions bind:this={sessions} />

<style>
  .pair {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(420px, 100%), 1fr));
    gap: 20px;
    margin-bottom: 32px;
  }
  /* Two panels side by side end at the same line. */
  .pair > :global(form),
  .pair :global(section) {
    display: flex;
    flex-direction: column;
    flex: 1;
  }
  .pair :global(section > .body) {
    flex: 1;
  }
  .fields {
    display: grid;
    gap: 16px;
  }
</style>
