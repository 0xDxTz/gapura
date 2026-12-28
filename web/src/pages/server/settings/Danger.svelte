<script lang="ts">
  import { api } from '$lib/api'
  import { confirm } from '$lib/confirm.svelte'
  import { t } from '$lib/i18n'
  import type { OpenServer } from '$lib/live/server.svelte'
  import { session } from '$lib/live/session.svelte'
  import { toasts } from '$lib/toasts.svelte'
  import Button from '$ui/Button.svelte'

  /** What cannot be undone, or stops everyone. Each acts at once, apart from the form above. */
  let { server, onreinstall }: { server: OpenServer; onreinstall: () => void } = $props()

  const live = $derived(server.live!)
  const name = $derived(live.info.name)
  const away = $derived(live.state === 'unknown')
  const mayDelete = $derived(session.admin || live.info.owner_id === session.user?.id)

  async function suspend(on: boolean) {
    const run = async () => server.set(await api.servers.update(server.id, { suspended: on }))
    const yes = on
      ? await confirm({ title: t('settings.suspend.title', { name }), body: t('settings.suspend.body'), action: t('settings.suspend'), danger: true, run })
      : await run().then(() => true, (e: Error) => (toasts.error(e.message), false))
    if (yes) toasts.ok(t(on ? 'settings.suspended' : 'settings.unsuspended', { name }))
  }

  const remove = () =>
    // The frame around this page notices that the server is gone and leaves.
    confirm({
      title: t('settings.delete.title', { name }),
      body: away ? t('settings.delete.force', { node: live.info.node_name }) : t('settings.delete.body'),
      action: t('settings.delete'),
      danger: true,
      type: name,
      run: () => api.servers.remove(server.id, away),
    })
</script>

{#snippet measure(title: string, text: string, action: string, run: () => unknown, { danger = false, disabled = false } = {})}
  <li>
    <div><b>{title}</b><p>{text}</p></div>
    <Button variant={danger ? 'danger' : 'plain'} {disabled} onclick={run}>{action}</Button>
  </li>
{/snippet}

<section>
  <h2>{t('settings.danger')}</h2>
  <ul>
    {#if live.can('settings.write')}
      {@render measure(t('settings.reinstall'), t('settings.reinstall.text'), t('settings.reinstall'), onreinstall, { disabled: away || live.state === 'installing' || live.info.suspended })}
    {/if}
    {#if session.admin}
      {#if live.info.suspended}
        {@render measure(t('settings.suspend'), t('settings.unsuspend.text'), t('settings.unsuspend'), () => suspend(false))}
      {:else}
        {@render measure(t('settings.suspend'), t('settings.suspend.text'), t('settings.suspend'), () => suspend(true))}
      {/if}
    {/if}
    {#if mayDelete}
      {@render measure(
        t('settings.delete'),
        away && !session.admin ? t('settings.delete.away', { node: live.info.node_name }) : t('settings.delete.text'),
        t('settings.delete'),
        remove,
        { danger: true, disabled: away && !session.admin },
      )}
    {/if}
  </ul>
</section>

<style>
  section {
    margin-top: 40px;
  }
  h2 {
    padding-bottom: 8px;
    font-weight: 650;
  }
  ul {
    border: 1px solid var(--line);
    border-radius: var(--r-panel);
    background: var(--surface);
  }
  li {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px 24px;
    padding: 16px 16px 16px 28px;
  }
  li + li {
    border-top: 1px solid var(--line);
  }
  b {
    font-weight: 600;
  }
  p {
    font-size: var(--t-13);
    color: var(--ink-2);
  }
  @media (max-width: 599px) {
    li {
      flex-direction: column;
      align-items: stretch;
      padding: 14px 16px 16px;
    }
  }
</style>
