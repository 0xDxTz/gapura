<script lang="ts">
  import { api } from '$lib/api'
  import { confirm } from '$lib/confirm.svelte'
  import { t } from '$lib/i18n'
  import type { OpenServer } from '$lib/live/server.svelte'
  import { session } from '$lib/live/session.svelte'
  import { toasts } from '$lib/toasts.svelte'
  import Button from '$ui/Button.svelte'

  /** What cannot be undone, or stops everyone. Each acts at once, apart from the form above. */
  let { server, onreinstall, onmove }: { server: OpenServer; onreinstall: () => void; onmove: () => void } = $props()

  const live = $derived(server.live!)
  const name = $derived(live.info.name)
  const away = $derived(live.state === 'unknown')
  const mayDelete = $derived(session.admin || live.info.owner_id === session.user?.id)

  /** With one node there is nowhere to move to. */
  let elsewhere = $state(false)
  $effect(() => {
    if (session.admin) void api.nodes.list().then((nodes) => (elsewhere = nodes.length > 1), () => {})
  })

  async function suspend(on: boolean) {
    const run = async () => server.set(await api.servers.update(server.id, { suspended: on }))
    const yes = on
      ? await confirm({ title: t('settings.suspend.title', { name }), body: t('settings.suspend.body'), action: t('settings.suspend'), danger: true, run })
      : await run().then(() => true, (e: Error) => (toasts.error(e.message), false))
    if (yes) toasts.ok(t(on ? 'settings.suspended' : 'settings.unsuspended', { name }))
  }

  async function remove() {
    const lost = away ? t('settings.delete.later', { node: live.info.node_name }) : t('settings.delete.body')
    // Without an answer the rest of the warning still stands.
    const n = live.can('databases.read') ? await api.databases.list(server.id).then((l) => l.items.length, () => 0) : 0
    // The frame around this page notices that the server is gone and leaves.
    await confirm({
      title: t('settings.delete.title', { name }),
      body: n ? `${lost} ${t('settings.delete.databases', { n })}` : lost,
      action: t('settings.delete'),
      danger: true,
      type: name,
      run: () => api.servers.remove(server.id),
    })
  }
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
      {@render measure(t('settings.reinstall'), t('settings.reinstall.text'), t('settings.reinstall'), onreinstall, { disabled: away || !!live.busy || live.state === 'installing' || live.info.suspended })}
    {/if}
    {#if session.admin && elsewhere}
      {@render measure(t('settings.move'), t('settings.move.text'), t('settings.move.action'), onmove, { disabled: away || !!live.busy || live.state === 'installing' || live.state === 'install_failed' })}
    {/if}
    {#if session.admin}
      {#if live.info.suspended}
        {@render measure(t('settings.suspend'), t('settings.unsuspend.text'), t('settings.unsuspend'), () => suspend(false))}
      {:else}
        {@render measure(t('settings.suspend'), t('settings.suspend.text'), t('settings.suspend'), () => suspend(true))}
      {/if}
    {/if}
    {#if mayDelete}
      {@render measure(t('settings.delete'), t('settings.delete.text'), t('settings.delete'), remove, { danger: true, disabled: !!live.busy })}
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
