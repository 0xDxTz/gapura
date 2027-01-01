<script lang="ts">
  import TriangleAlert from '@lucide/svelte/icons/triangle-alert'
  import { api, type ServerDetail } from '$lib/api'
  import { Form } from '$lib/form.svelte'
  import { i18n, t } from '$lib/i18n'
  import type { LiveServer } from '$lib/live/servers.svelte'
  import { href, router } from '$lib/router/router.svelte'
  import StopFirst, { stopped } from '$lib/server/StopFirst.svelte'
  import { movingVersion } from '$lib/server/version'
  import Button from '$ui/Button.svelte'
  import Choices from '$ui/Choices.svelte'
  import Dialog from '$ui/Dialog.svelte'
  import Field from '$ui/Field.svelte'
  import FormError from '$ui/FormError.svelte'
  import Notice from '$ui/Notice.svelte'
  import TextInput from '$ui/TextInput.svelte'

  /**
   * Runs the installer again, with or without what is there now. When nobody knows which version the files are of,
   * keeping them means to say it or to accept another one. `keep` leaves out deleting them.
   */
  let { server, detail, keep = false, onclose }: { server: LiveServer; detail: ServerDetail; keep?: boolean; onclose: () => void } = $props()

  // What it is asked about is decided when it opens.
  // svelte-ignore state_referenced_locally
  const { unknown_version: unknown, variables, template } = detail
  const set = (unknown && variables[unknown]) || ''
  const setting = template.variables.find((v) => v.key === unknown)?.name ?? ''
  const moving = $derived(movingVersion(detail))

  let how = $state<'keep' | 'same' | 'update' | 'wipe'>(unknown ? 'same' : 'keep')
  /** Empty also when the settings name one: that is what the other choice installs. */
  let version = $state('')
  const form = new Form()
  void i18n.need('games') // not every page this opens on has the names of settings
  const id = $props.id()

  const options = $derived([
    ...(unknown
      ? [
          { value: 'same' as const, label: t('settings.reinstall.same'), hint: t('settings.reinstall.same.hint') },
          { value: 'update' as const, label: t('settings.reinstall.update'), hint: t('settings.reinstall.update.hint', { version: set }), danger: true },
        ]
      : [{ value: 'keep' as const, label: t('settings.reinstall.keep'), hint: t('settings.reinstall.keep.hint') }]),
    ...(keep ? [] : [{ value: 'wipe' as const, label: t('settings.reinstall.wipe'), hint: t('settings.reinstall.wipe.hint'), danger: true }]),
  ])

  const submit = form.submit(async () => {
    await api.servers.reinstall(server.id, {
      wipe: how === 'wipe',
      ...(how === 'same' && { version: version.trim() }),
      ...(how === 'update' && { accept_update: true }),
    })
    onclose()
    // The console shows how the installation goes.
    void router.go(href('server.console', { id: server.id }))
  })
</script>

<Dialog open title={t('settings.reinstall.title', { name: server.info.name })} width={500} locked={form.busy} {onclose}>
  <form {id} onsubmit={submit} novalidate>
    {#if unknown}<p>{t('settings.reinstall.unknown')}</p>{/if}
    <Choices label={t('settings.reinstall')} bind:value={how} {options} />
    {#if how === 'same'}
      <Field label={i18n.game(setting)} hint={t('settings.reinstall.same.where')} error={form.fields.version}>
        <TextInput bind:value={version} placeholder="1.21.11" autocomplete="off" spellcheck={false} />
      </Field>
    {:else if moving && how !== 'wipe'}
      <Notice icon={TriangleAlert} tone="warn" title={t('settings.reinstall.latest')}>
        <p>{t('settings.reinstall.latest.body', { name: i18n.game(moving.name), version: moving.value })}</p>
        {#snippet actions()}
          {#if server.can('backups.read')}<Button href={href('server.backups', { id: server.id })}>{t('tab.backups')}</Button>{/if}
        {/snippet}
      </Notice>
    {/if}
    <StopFirst {server} />
    <FormError message={form.message} />
  </form>
  {#snippet actions()}
    <Button onclick={onclose} disabled={form.busy}>{t('ui.cancel')}</Button>
    <Button
      type="submit"
      form={id}
      variant={how === 'wipe' || how === 'update' ? 'danger-fill' : 'primary'}
      busy={form.busy}
      disabled={!stopped(server) || (how === 'same' && !version.trim())}>{t('settings.reinstall')}</Button
    >
  {/snippet}
</Dialog>

<style>
  form {
    display: grid;
    gap: 16px;
  }
</style>
