<script lang="ts">
  import type { SFTPInfo } from '$lib/api'
  import { t } from '$lib/i18n'
  import { session } from '$lib/live/session.svelte'
  import { href } from '$lib/router/router.svelte'
  import Button from '$ui/Button.svelte'
  import Copy from '$ui/Copy.svelte'
  import Dialog from '$ui/Dialog.svelte'

  /** Everything one has to type into an SFTP app, and what to answer when it asks for a password. */
  let { sftp, readOnly, onclose }: { sftp: SFTPInfo; readOnly: boolean; onclose: () => void } = $props()

  const url = $derived(`sftp://${encodeURIComponent(sftp.username)}@${sftp.host}:${sftp.port}`)
</script>

<Dialog open title={t('files.sftp.title')} {onclose} width={500}>
  {#if !sftp.enabled}
    <p>{t('files.sftp.off')}</p>
  {:else}
    <p>{t('files.sftp.text')}</p>
    <dl>
      <dt>{t('files.sftp.host')}</dt><dd><Copy value={sftp.host} /></dd>
      <dt>{t('files.sftp.port')}</dt><dd><Copy value={String(sftp.port)} /></dd>
      <dt>{t('files.sftp.user')}</dt><dd><Copy value={sftp.username} /></dd>
    </dl>
    <h3>{t('files.sftp.sign')}</h3>
    {#if session.user?.totp_enabled}
      <p>{t('files.sftp.sign.totp')}</p>
      <p class="sample mono" aria-hidden="true">••••••••••<b>123456</b></p>
      <p>{t('files.sftp.sign.totp.again')}</p>
    {:else}
      <p>{t('files.sftp.sign.password')}</p>
    {/if}
    <p>{t('files.sftp.sign.key')} <a href={href('account.keys')}>{t('files.sftp.sign.key.link')}</a></p>
    {#if readOnly}<p>{t('files.sftp.readonly')}</p>{/if}
  {/if}
  {#snippet actions()}
    {#if sftp.enabled}<Button href={url}>{t('files.sftp.open')}</Button>{/if}
    <Button variant="primary" onclick={onclose}>{t('ui.close')}</Button>
  {/snippet}
</Dialog>

<style>
  p {
    color: var(--ink-2);
  }
  p + p {
    margin-top: 8px;
  }
  dl {
    display: grid;
    grid-template-columns: max-content minmax(0, 1fr);
    margin: 18px 0 22px;
    border: 1px solid var(--line);
    border-radius: var(--r-control);
  }
  dt,
  dd {
    display: flex;
    align-items: center;
    min-width: 0;
    min-height: 42px;
    padding: 0 14px;
  }
  dt {
    color: var(--ink-2);
    font-size: var(--t-13);
  }
  dt:nth-of-type(n + 2),
  dd:nth-of-type(n + 2) {
    border-top: 1px solid var(--line);
  }
  dd :global(button) {
    color: var(--ink);
  }
  dd :global(button svg) {
    opacity: 1;
  }
  h3 {
    margin-bottom: 4px;
    font-weight: 650;
  }
  .sample {
    padding: 8px 12px;
    border-radius: var(--r-small);
    background: var(--raised);
    letter-spacing: 0.04em;
  }
  b {
    color: var(--ink);
  }
</style>
