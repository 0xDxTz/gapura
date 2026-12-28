<script lang="ts">
  import type { Backup } from '$lib/api'
  import { Form } from '$lib/form.svelte'
  import { fmt, t } from '$lib/i18n'
  import type { LiveServer } from '$lib/live/servers.svelte'
  import StopFirst, { stopped } from '$lib/server/StopFirst.svelte'
  import Button from '$ui/Button.svelte'
  import Choices from '$ui/Choices.svelte'
  import Dialog from '$ui/Dialog.svelte'
  import FormError from '$ui/FormError.svelte'

  /** Everything to know before a restore, and the stop it needs. */
  interface Props {
    backup: Backup
    server: LiveServer
    restore: (wipe: boolean) => Promise<unknown>
    onclose: () => void
  }
  let { backup, server, restore, onclose }: Props = $props()

  let how = $state<'keep' | 'wipe'>('keep')
  const form = new Form()
  const id = $props.id()
</script>

<Dialog open title={t('backups.restore.title', { name: backup.name })} width={500} locked={form.busy} {onclose}>
  <form {id} onsubmit={form.submit(async () => { await restore(how === 'wipe'); onclose() })}>
    <p>{t('backups.restore.body', { date: fmt.dateTime(backup.created_at) })}</p>
    <Choices
      label={t('backups.restore')}
      bind:value={how}
      options={[
        { value: 'keep', label: t('backups.restore.keep'), hint: t('backups.restore.keep.hint') },
        { value: 'wipe', label: t('backups.restore.wipe'), hint: t('backups.restore.wipe.hint'), danger: true },
      ]}
    />
    <StopFirst {server} />
    <FormError message={form.message} />
  </form>
  {#snippet actions()}
    <Button onclick={onclose} disabled={form.busy}>{t('ui.cancel')}</Button>
    <Button type="submit" form={id} variant="danger-fill" busy={form.busy} disabled={!stopped(server)}>{t('backups.restore')}</Button>
  {/snippet}
</Dialog>

<style>
  form {
    display: grid;
    gap: 16px;
  }
  p {
    color: var(--ink-2);
  }
</style>
