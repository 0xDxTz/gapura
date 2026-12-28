<script lang="ts">
  import { api } from '$lib/api'
  import { Form } from '$lib/form.svelte'
  import { t } from '$lib/i18n'
  import type { LiveServer } from '$lib/live/servers.svelte'
  import { href, router } from '$lib/router/router.svelte'
  import StopFirst, { stopped } from '$lib/server/StopFirst.svelte'
  import Button from '$ui/Button.svelte'
  import Choices from '$ui/Choices.svelte'
  import Dialog from '$ui/Dialog.svelte'
  import FormError from '$ui/FormError.svelte'

  /** Runs the installer again, with or without what is there now. */
  let { server, onclose }: { server: LiveServer; onclose: () => void } = $props()

  let how = $state<'keep' | 'wipe'>('keep')
  const form = new Form()
  const id = $props.id()

  const submit = form.submit(async () => {
    await api.servers.reinstall(server.id, how === 'wipe')
    onclose()
    // The console shows how the installation goes.
    void router.go(href('server.console', { id: server.id }))
  })
</script>

<Dialog open title={t('settings.reinstall.title', { name: server.info.name })} width={500} locked={form.busy} {onclose}>
  <form {id} onsubmit={submit}>
    <Choices
      label={t('settings.reinstall')}
      bind:value={how}
      options={[
        { value: 'keep', label: t('settings.reinstall.keep'), hint: t('settings.reinstall.keep.hint') },
        { value: 'wipe', label: t('settings.reinstall.wipe'), hint: t('settings.reinstall.wipe.hint'), danger: true },
      ]}
    />
    <StopFirst {server} />
    <FormError message={form.message} />
  </form>
  {#snippet actions()}
    <Button onclick={onclose} disabled={form.busy}>{t('ui.cancel')}</Button>
    <Button type="submit" form={id} variant={how === 'wipe' ? 'danger-fill' : 'primary'} busy={form.busy} disabled={!stopped(server)}>{t('settings.reinstall')}</Button>
  {/snippet}
</Dialog>

<style>
  form {
    display: grid;
    gap: 16px;
  }
</style>
