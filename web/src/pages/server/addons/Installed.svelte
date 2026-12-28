<script lang="ts">
  import ArrowUp from '@lucide/svelte/icons/arrow-up'
  import Ellipsis from '@lucide/svelte/icons/ellipsis'
  import ExternalLink from '@lucide/svelte/icons/external-link'
  import History from '@lucide/svelte/icons/history'
  import Trash from '@lucide/svelte/icons/trash-2'
  import TriangleAlert from '@lucide/svelte/icons/triangle-alert'
  import type { Addon } from '$lib/api'
  import { confirm } from '$lib/confirm.svelte'
  import { t } from '$lib/i18n'
  import { href } from '$lib/router/router.svelte'
  import Button from '$ui/Button.svelte'
  import Fold from '$ui/Fold.svelte'
  import IconButton from '$ui/IconButton.svelte'
  import Menu from '$ui/Menu.svelte'
  import Rows from '$ui/Rows.svelte'
  import Switch from '$ui/Switch.svelte'
  import AddonIcon from './AddonIcon.svelte'
  import type { Shelf } from './shelf.svelte'

  /** What is on the server: switch it, update it, take it off. */
  interface Props {
    shelf: Shelf
    write: boolean
    server: string
    /** The folder they are in, for the files nobody installed here. */
    dir: string
    onopen: (addon: Addon) => void
  }
  let { shelf, write, server, dir, onopen }: Props = $props()

  const list = $derived(shelf.list!)

  const remove = (addon: Addon) =>
    confirm({
      title: t('addons.remove.title', { name: addon.name }),
      body: addon.needed_by?.length ? `${t('addons.needed', { names: addon.needed_by.join(', ') })} ${t('addons.remove.body')}` : t('addons.remove.body'),
      action: t('addons.remove'),
      danger: true,
      run: () => shelf.remove(addon),
    })

  async function turn(addon: Addon, on: boolean) {
    const names = on ? [] : (addon.needed_by ?? [])
    const yes =
      !names.length ||
      (await confirm({
        title: t('addons.off.title', { name: addon.name }),
        body: t('addons.needed', { names: names.join(', ') }),
        action: t('addons.off.action'),
        danger: true,
      }))
    if (yes) void shelf.enable(addon, on)
  }

  const clean = () =>
    confirm({
      title: t('addons.unused.title', { n: shelf.unused.length }),
      body: t('addons.unused.body', { names: shelf.unused.map((a) => a.name).join(', ') }),
      action: t('addons.remove'),
      danger: true,
      run: () => shelf.removeUnused(),
    })
</script>

{#snippet row(addon: Addon)}
  {const busy = $derived(shelf.isBusy(addon.id))}
  <article class={{ off: !addon.enabled }}>
    <AddonIcon src={addon.icon} name={addon.name} />
    <div class="name">
      <h3><button type="button" class="clip" onclick={() => onopen(addon)}>{addon.name}</button></h3>
      <p>
        <span class="mono">{addon.version}</span>
        {#if addon.missing}<span class="missing"><TriangleAlert size={13} />{t('addons.missing')}</span>
        {:else if !addon.enabled}<span>{t('addons.off')}</span>
        {:else if addon.needed_by?.length}<span class="along">{t('addons.needed.by', { names: addon.needed_by.join(', ') })}</span>
        {:else if addon.dependency}<span class="along">{t(addon.needed_by ? 'addons.unused' : 'addons.dependency')}</span>{/if}
      </p>
    </div>
    <div class="actions">
      {#if write && addon.missing}
        <Button size="small" {busy} onclick={() => shelf.update(addon, addon.version_id)}>{t('addons.again')}</Button>
      {:else if addon.update}
        {#if write}
          <Button size="small" icon={ArrowUp} {busy} title={t('addons.update.to', { version: addon.update.version })} onclick={() => shelf.update(addon)}>{addon.update.version}</Button>
        {:else}<span class="newer">{t('addons.newer', { version: addon.update.version })}</span>{/if}
      {/if}
      {#if write}
        <Switch bare label={t('addons.enabled', { name: addon.name })} disabled={busy || addon.missing} bind:checked={() => addon.enabled, (on) => void turn(addon, on)} />
      {/if}
      <Menu
        items={[
          { label: t('addons.versions'), icon: History, run: () => onopen(addon) },
          { label: t('addons.page', { source: t(`addons.source.${addon.source as 'modrinth'}`) }), icon: ExternalLink, run: () => window.open(addon.url, '_blank', 'noreferrer') },
          write && 'line',
          write && { label: t('addons.remove'), icon: Trash, danger: true, disabled: busy, run: () => void remove(addon) },
        ]}
      >
        {#snippet trigger(props)}<IconButton {...props} icon={Ellipsis} label={t('addons.menu', { name: addon.name })} />{/snippet}
      </Menu>
    </div>
  </article>
{/snippet}

<Rows label={t('addons.installed.list')} rows={list.items} rowKey={(a) => a.id} {row} />

{#if shelf.unchecked}<p class="unchecked">{t('addons.unchecked')} {shelf.unchecked}</p>{/if}
{#if write && shelf.unused.length}
  <div class="unused">
    <p>{t('addons.unused.offer', { n: shelf.unused.length })}</p>
    <Button size="small" onclick={clean}>{t('addons.unused.action')}</Button>
  </div>
{/if}
{#if list.unmanaged.length}
  <div class="unmanaged">
    <Fold title={t('addons.unmanaged', { n: list.unmanaged.length })} text={t('addons.unmanaged.text')}>
      <ul class="mono">{#each list.unmanaged as file (file)}<li>{file}</li>{/each}</ul>
      <a href={href('server.files', { id: server }, { path: `/${dir}` })}>{t('addons.unmanaged.open', { dir })}</a>
    </Fold>
  </div>
{/if}

<style>
  article {
    display: grid;
    grid-template-columns: 40px minmax(0, 1fr) auto;
    align-items: center;
    gap: 0 16px;
    min-height: 68px;
    padding: 12px 10px 12px 16px;
  }
  .name {
    min-width: 0;
  }
  h3 {
    display: flex;
    font-size: var(--t-16);
    font-weight: 600;
    letter-spacing: -0.01em;
    line-height: 1.4;
  }
  h3 button {
    text-align: left;
    border-radius: 4px;
  }
  @media (hover: hover) {
    h3 button:hover {
      text-decoration: underline;
      text-underline-offset: 0.2em;
      text-decoration-thickness: 1px;
    }
  }
  p {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0 12px;
    font-size: var(--t-13);
    color: var(--ink-2);
  }
  .along {
    color: var(--ink-3);
  }
  .missing {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    color: var(--warn);
  }
  /* Switched off, but still something one can read and act on. */
  .off > :global(:first-child) {
    filter: grayscale(1);
    opacity: 0.55;
  }
  .off h3 {
    color: var(--ink-2);
  }
  .actions {
    display: flex;
    align-items: center;
    gap: 6px;
  }
  .actions > :global(label) {
    margin-left: 8px;
  }
  .newer {
    font-size: var(--t-13);
    color: var(--ink-2);
  }
  .unmanaged {
    margin-top: 22px;
  }
  .unchecked,
  .unused {
    margin-top: 14px;
  }
  .unused {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px 14px;
  }
  li {
    padding: 3px 0;
    overflow-wrap: anywhere;
  }
  a {
    display: inline-block;
    margin-top: 10px;
    font-size: var(--t-13);
    font-weight: 600;
  }
  @media (max-width: 599px) {
    article {
      gap: 0 12px;
      padding: 12px 4px 12px 12px;
    }
    .actions {
      gap: 0;
    }
    /* The new version goes below, where there is room for a finger. */
    .actions:has(> :global(.button.small)) {
      display: contents;
    }
    .actions > :global(.button.small) {
      grid-column: 2;
      grid-row: 2;
      justify-self: start;
      margin-top: 8px;
    }
    .actions > :global(label) {
      margin-left: 0;
    }
    article:has(:global(.button.small)) {
      grid-template-columns: 40px minmax(0, 1fr) auto auto;
    }
  }
</style>
