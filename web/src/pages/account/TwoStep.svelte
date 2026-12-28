<script lang="ts">
  import ShieldCheck from '@lucide/svelte/icons/shield-check'
  import ShieldOff from '@lucide/svelte/icons/shield-off'
  import Download from '@lucide/svelte/icons/download'
  import CopyIcon from '@lucide/svelte/icons/copy'
  import { api, type TOTPSetup } from '$lib/api'
  import { copy } from '$lib/clipboard'
  import { Form } from '$lib/form.svelte'
  import { t } from '$lib/i18n'
  import { session } from '$lib/live/session.svelte'
  import { toasts } from '$lib/toasts.svelte'
  import Button from '$ui/Button.svelte'
  import Checkbox from '$ui/Checkbox.svelte'
  import Copy from '$ui/Copy.svelte'
  import Dialog from '$ui/Dialog.svelte'
  import Field from '$ui/Field.svelte'
  import FormError from '$ui/FormError.svelte'
  import Panel from '$ui/Panel.svelte'
  import PasswordInput from '$ui/PasswordInput.svelte'
  import TextInput from '$ui/TextInput.svelte'
  import QrCode from './QrCode.svelte'

  const id = $props.id()
  const on = $derived(session.user!.totp_enabled)

  let setup = $state.raw<TOTPSetup | null>(null)
  let codes = $state.raw<string[] | null>(null)
  let turningOff = $state(false)
  let open = $state(false)
  let code = $state('')
  let password = $state('')
  let saved = $state(false)

  const begin = new Form()
  const enable = new Form()
  const disable = new Form()

  const start = begin.submit(async () => {
    setup = await api.account.totpSetup()
    code = ''
    codes = null
    saved = false
    enable.reset()
    open = true
  })
  const confirm = enable.submit(async () => {
    codes = (await api.account.totpEnable({ code: code.replace(/\s/g, '') })).codes
    session.user = { ...session.user!, totp_enabled: true }
  })
  const stop = disable.submit(async () => {
    await api.account.totpDisable({ password })
    session.user = { ...session.user!, totp_enabled: false }
    turningOff = false
    toasts.ok(t('account.totp.off.done'))
  })

  // "ABCD EFGH …" is easier to type from a screen.
  const spaced = $derived(setup?.secret.replace(/(.{4})(?=.)/g, '$1 ') ?? '')

  const text = $derived(codes?.join('\n') ?? '')
  async function copyAll() {
    if (await copy(text)) toasts.ok(t('account.codes.copied'))
    else toasts.error(t('ui.copy.failed'))
  }
  function download() {
    const link = document.createElement('a')
    link.href = URL.createObjectURL(new Blob([`${session.brand}, ${session.user!.username}, ${location.host}\n\n${text}\n`], { type: 'text/plain' }))
    link.download = `${session.brand.toLowerCase()}-recovery-codes.txt`
    link.click()
    URL.revokeObjectURL(link.href)
  }
</script>

<Panel title={t('signin.code.title')} text={t('account.totp.text')}>
  <div class={['state', { on }]}>
    {#if on}<ShieldCheck size={22} strokeWidth={1.8} />{:else}<ShieldOff size={22} strokeWidth={1.8} />{/if}
    <div>
      <b>{t(on ? 'account.totp.on' : 'account.totp.off')}</b>
      <p>{t(on ? 'account.totp.on.text' : 'account.totp.off.text')}</p>
    </div>
  </div>
  <FormError message={begin.message} />
  {#snippet footer()}
    {#if on}
      <Button
        onclick={() => {
          password = ''
          disable.reset()
          turningOff = true
        }}>{t('account.totp.disable')}</Button
      >
    {:else}
      <Button busy={begin.busy} onclick={start}>{t('account.totp.enable')}</Button>
    {/if}
  {/snippet}
</Panel>

<Dialog bind:open title={t(codes ? 'account.codes' : 'signin.code.title')} width={codes ? 460 : 560} locked={enable.busy || (!!codes && !saved)}>
  {#if codes}
    <div class="stack">
      <p>{t('account.codes.text')}</p>
      <ol>{#each codes as one (one)}<li class="mono">{one}</li>{/each}</ol>
      <div class="ways">
        <Button icon={CopyIcon} onclick={copyAll}>{t('ui.copy')}</Button>
        <Button icon={Download} onclick={download}>{t('account.codes.download')}</Button>
      </div>
      <Checkbox bind:checked={saved} label={t('account.codes.saved')} />
    </div>
  {:else if setup}
    <form novalidate id="{id}-enable" class="scan" onsubmit={confirm}>
      <QrCode text={setup.url} />
      <div class="stack">
        <p>{t('account.totp.scan')}</p>
        <Field label={t('signin.code')} error={enable.fields.code}>
          <TextInput bind:value={code} mono autofocus inputmode="numeric" autocomplete="one-time-code" maxlength={7} placeholder="000000" />
        </Field>
        <FormError message={enable.message} />
        <div class="key">
          <small>{t('account.totp.manual')}</small>
          <Copy value={setup.secret} text={spaced} block />
        </div>
      </div>
    </form>
  {/if}
  {#snippet actions()}
    {#if codes}
      <Button variant="primary" disabled={!saved} onclick={() => ((open = false), toasts.ok(t('account.totp.on.done')))}>{t('ui.done')}</Button>
    {:else}
      <Button onclick={() => (open = false)} disabled={enable.busy}>{t('ui.cancel')}</Button>
      <Button type="submit" form="{id}-enable" variant="primary" busy={enable.busy} disabled={code.replace(/\s/g, '').length < 6}>{t('account.totp.enable')}</Button>
    {/if}
  {/snippet}
</Dialog>

<Dialog bind:open={turningOff} title={t('account.totp.disable.title')} locked={disable.busy}>
  <form novalidate id="{id}-disable" class="stack" onsubmit={stop}>
    <p>{t('account.totp.disable.text')}</p>
    <Field label={t('account.password.current')} error={disable.fields.password}>
      <PasswordInput bind:value={password} autocomplete="current-password" autofocus />
    </Field>
    <FormError message={disable.message} />
  </form>
  {#snippet actions()}
    <Button onclick={() => (turningOff = false)} disabled={disable.busy}>{t('ui.cancel')}</Button>
    <Button type="submit" form="{id}-disable" variant="danger-fill" busy={disable.busy} disabled={!password}>{t('account.totp.disable')}</Button>
  {/snippet}
</Dialog>

<style>
  .state {
    display: flex;
    gap: 14px;
    max-width: 60ch;
  }
  .state > :global(svg) {
    margin-top: 1px;
    color: var(--ink-3);
  }
  .on > :global(svg) {
    color: var(--ok);
  }
  .state b {
    font-weight: 650;
  }
  p,
  small {
    color: var(--ink-2);
  }
  small {
    font-size: var(--t-13);
  }
  .stack {
    display: grid;
    gap: 16px;
    align-content: start;
    min-width: 0;
  }
  .scan {
    display: grid;
    grid-template-columns: 216px minmax(0, 1fr);
    gap: 24px;
  }
  .key {
    display: grid;
    gap: 6px;
  }
  ol {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 10px 24px;
    padding: 16px 20px;
    border: 1px solid var(--line);
    border-radius: var(--r-control);
    background: var(--raised);
    font-size: var(--t-16);
  }
  .ways {
    display: flex;
    gap: 8px;
  }
  @media (max-width: 599px) {
    .scan {
      grid-template-columns: 1fr;
      justify-items: center;
    }
    .scan .stack {
      width: 100%;
    }
  }
</style>
