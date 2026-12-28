<script lang="ts">
  import Monitor from '@lucide/svelte/icons/monitor'
  import Moon from '@lucide/svelte/icons/moon'
  import Sun from '@lucide/svelte/icons/sun'
  import { api } from '$lib/api'
  import { Form } from '$lib/form.svelte'
  import { fmt, i18n, t } from '$lib/i18n'
  import { session } from '$lib/live/session.svelte'
  import QuotaMeter from '$lib/server/QuotaMeter.svelte'
  import { theme } from '$lib/theme.svelte'
  import { toasts } from '$lib/toasts.svelte'
  import Button from '$ui/Button.svelte'
  import Field from '$ui/Field.svelte'
  import FormError from '$ui/FormError.svelte'
  import Panel from '$ui/Panel.svelte'
  import Segmented from '$ui/Segmented.svelte'
  import TextInput from '$ui/TextInput.svelte'
  import Head from './Head.svelte'

  const user = $derived(session.user!)
  let username = $state(session.user!.username)
  let email = $state(session.user!.email)
  const dirty = $derived(username !== user.username || email !== user.email)

  // What is used changes with every server, so the numbers on the right are asked for again.
  void api.account.get().then((fresh) => (session.user = fresh), () => {})

  const form = new Form()
  const save = form.submit(async () => {
    session.user = await api.account.update({ username, email })
    username = session.user.username
    email = session.user.email
    toasts.ok(t('account.saved'))
  })
</script>

<Head />

<div class="split">
  <div class="main">
    <form novalidate onsubmit={save}>
      <Panel title={t('account.profile')}>
        <div class="fields">
          <Field label={t('setup.username')} hint={t('account.username.hint')} error={form.fields.username}>
            <TextInput bind:value={username} autocomplete="username" autocapitalize="off" spellcheck={false} />
          </Field>
          <Field label={t('setup.email')} error={form.fields.email}>
            <TextInput bind:value={email} type="email" autocomplete="email" />
          </Field>
        </div>
        <FormError message={form.message} />
        {#snippet footer()}<Button type="submit" variant="primary" busy={form.busy} disabled={!dirty}>{t('account.save')}</Button>{/snippet}
      </Panel>
    </form>

    <Panel title={t('account.look')} text={t('account.look.text')}>
      <div class="look">
        <div>
          <span>{t('account.theme')}</span>
          <Segmented
            label={t('account.theme')}
            value={theme.choice}
            onchange={(choice) => theme.set(choice)}
            options={[
              { value: 'system', label: t('theme.system'), icon: Monitor },
              { value: 'light', label: t('theme.light'), icon: Sun },
              { value: 'dark', label: t('theme.dark'), icon: Moon },
            ]}
          />
        </div>
        <div>
          <span>{t('account.language')}</span>
          <Segmented
            label={t('account.language')}
            value={i18n.locale}
            onchange={(locale) => void i18n.set(locale)}
            options={[
              { value: 'en', label: 'English' },
              { value: 'id', label: 'Bahasa Indonesia' },
            ]}
          />
        </div>
      </div>
    </Panel>
  </div>

  <div class="side">
    <h2>{t(session.admin ? 'users.usage' : 'account.quota')}</h2>
    {#if session.admin || user.quota.servers || user.usage.servers}
      <QuotaMeter quota={user.quota} usage={user.usage} free={session.admin} />
    {/if}
    <p>
      {#if session.admin}{t('account.quota.admin')}{:else if !user.quota.servers}{t('create.denied')}{:else}{t('account.quota.text')}{/if}
    </p>
    <p>{t('account.since', { date: fmt.date(user.created_at) })}</p>
  </div>
</div>

<style>
  .split {
    display: grid;
    grid-template-columns: minmax(0, 1fr) 264px;
    align-items: start;
    gap: 48px;
  }
  .main {
    display: grid;
    gap: 20px;
  }
  .fields {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(240px, 100%), 1fr));
    gap: 18px 24px;
    margin-bottom: 4px;
  }
  .look {
    display: grid;
    gap: 14px;
  }
  .look div {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px 16px;
  }
  .look span {
    width: 110px;
    font-weight: 600;
    font-size: var(--t-13);
  }
  .side {
    display: grid;
    gap: 14px;
    color: var(--ink-2);
  }
  h2 {
    font-weight: 650;
    color: var(--ink);
  }
  .side p {
    font-size: var(--t-13);
  }
  @media (max-width: 999px) {
    .split {
      grid-template-columns: minmax(0, 1fr);
      gap: 28px;
    }
  }
  @media (max-width: 599px) {
    .look span {
      width: 100%;
    }
  }
</style>
