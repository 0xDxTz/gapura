<script lang="ts">
  import Check from '@lucide/svelte/icons/check'
  import Download from '@lucide/svelte/icons/download'
  import ExternalLink from '@lucide/svelte/icons/external-link'
  import { api, ApiError, type AddonProjectDetail, type AddonVersion } from '$lib/api'
  import { fmt, t } from '$lib/i18n'
  import Button from '$ui/Button.svelte'
  import Dialog from '$ui/Dialog.svelte'
  import ErrorState from '$ui/ErrorState.svelte'
  import Segmented from '$ui/Segmented.svelte'
  import Skeleton from '$ui/Skeleton.svelte'
  import Time from '$ui/Time.svelte'
  import AddonIcon from './AddonIcon.svelte'
  import type { Shelf } from './shelf.svelte'

  /** One plugin or mod with all its versions, whether it is installed or not. */
  interface Props {
    shelf: Shelf
    server: string
    write: boolean
    /** What is known already, so that the dialog opens with a face. */
    about: { source: string; id: string; name: string; icon?: string; url: string }
    onclose: () => void
  }
  let { shelf, server, write, about, onclose }: Props = $props()

  let project = $state.raw<AddonProjectDetail | null>(null)
  let error = $state('')

  async function load() {
    error = ''
    try {
      project = await api.addons.project(server, about.source, about.id)
    } catch (e) {
      error = e instanceof ApiError ? e.message : t('error.internal')
    }
  }
  void load()

  const installed = $derived(shelf.list!.items.find((a) => a.source === about.source && a.project_id === about.id))
  const busy = $derived(shelf.isBusy(`${about.source}/${about.id}`) || (!!installed && shelf.isBusy(installed.id)))
  const releases = $derived(project?.versions.filter((v) => v.channel === 'release') ?? [])
  /** What "newest" means everywhere else too: a release, and only without one something less finished. */
  const best = $derived(releases.find((v) => v.compatible) ?? project?.versions.find((v) => v.compatible))
  const game = $derived(shelf.list!.game_version)

  // Some projects publish a test version a day, which buries what people look for.
  const mixed = $derived(!!project && releases.length > 0 && releases.length < project.versions.length)
  let wanted = $state<'releases' | 'all' | null>(null)
  const show = $derived(wanted ?? (project?.versions.some((v) => v.id === installed?.version_id && v.channel !== 'release') ? 'all' : 'releases'))
  const versions = $derived(mixed && show === 'releases' ? releases : (project?.versions ?? []))

  const order = new Intl.Collator('en', { numeric: true })
  /** "1.21.11, 1.21.10, 1.21.9 and 4 more": the version of this server first, then the newest. */
  const games = (v: AddonVersion) => {
    const some = v.game_versions
      .toSorted((a, b) => Number(b === game) - Number(a === game) || order.compare(b, a))
      .slice(0, 3)
      .join(', ')
    return v.game_versions.length > 3 ? t('addons.games.more', { some, n: v.game_versions.length - 3 }) : some
  }
  const take = (version?: string) => (installed ? shelf.update(installed, version) : shelf.install(about, version))
</script>

<Dialog open title={about.name} width={680} {onclose}>
  <div class="head">
    <AddonIcon src={project?.icon ?? about.icon} name={about.name} size={56} />
    <div>
      {#if project}
        <p>{project.summary}</p>
        <div class="facts num">
          <span>{t('addons.by', { name: project.author })}</span>
          <span title={t('addons.downloads')}><Download size={13} />{fmt.compact(project.downloads)}</span>
          <a href={about.url} target="_blank" rel="noreferrer">{t('addons.page', { source: t(`addons.source.${about.source as 'modrinth'}`) })}<ExternalLink size={13} /></a>
        </div>
      {:else if !error}<Skeleton height={16} count={2} gap={8} />{/if}
    </div>
  </div>

  {#if error}
    <ErrorState message={error} retry={load} />
  {:else if !project}
    <Skeleton height={46} count={5} gap={6} />
  {:else}
    {#if !best && project.versions.length}<p class="none">{game ? t('addons.incompatible', { version: game }) : t('addons.unknown.short')}</p>{/if}
    <div class="title">
      <h3>{t('addons.versions')}</h3>
      {#if mixed}
        <Segmented
          label={t('addons.versions')}
          value={show}
          onchange={(v) => (wanted = v)}
          options={[
            { value: 'releases', label: t('addons.releases') },
            { value: 'all', label: t('addons.betas') },
          ]}
        />
      {/if}
    </div>
    <ul>
      {#each versions as version (version.id)}
        {const current = $derived(installed?.version_id === version.id)}
        <li class={{ unfit: !version.compatible }}>
          <div>
            <b class="mono">{version.version}</b>
            {#if version.channel !== 'release'}<span class="channel">{t(version.channel === 'alpha' ? 'addons.alpha' : 'addons.beta')}</span>{/if}
            {#if version === best && !current}<span class="best">{t('addons.best')}</span>{/if}
            <small class="num">{t('addons.for', { versions: games(version) })}</small>
          </div>
          <small class="when num">{fmt.bytes(version.size_bytes)}<br /><Time at={version.published_at} /></small>
          <div class="act">
            {#if current}<span class="has"><Check size={15} strokeWidth={2.4} />{t('addons.has')}</span>
            {:else if write}
              <Button size="small" variant={version.compatible ? 'plain' : 'quiet'} disabled={busy} title={version.compatible ? undefined : t('addons.unfit')} onclick={() => take(version.id)}>
                {t(!version.compatible ? 'addons.anyway' : installed ? 'addons.switch' : 'addons.install')}
              </Button>
            {/if}
          </div>
        </li>
      {/each}
    </ul>
  {/if}

  {#snippet actions()}
    <Button onclick={onclose}>{t('ui.close')}</Button>
    {#if write && best && installed?.version_id !== best.id}
      <Button variant="primary" {busy} onclick={() => take(best.id)}>
        {installed ? t('addons.update.to', { version: best.version }) : t('addons.install.version', { version: best.version })}
      </Button>
    {/if}
  {/snippet}
</Dialog>

<style>
  .head {
    display: grid;
    grid-template-columns: 56px minmax(0, 1fr);
    gap: 18px;
    padding: 6px 0 22px;
  }
  p {
    color: var(--ink-2);
  }
  .facts {
    display: flex;
    flex-wrap: wrap;
    gap: 2px 18px;
    margin-top: 6px;
    font-size: var(--t-13);
    color: var(--ink-3);
  }
  .facts > :global(*) {
    display: inline-flex;
    align-items: center;
    gap: 5px;
  }
  a {
    font-weight: 600;
  }
  .none {
    margin-bottom: 16px;
    color: var(--warn);
  }
  .title {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    padding-bottom: 10px;
  }
  h3 {
    font-size: var(--t-13);
    font-weight: 600;
    color: var(--ink-3);
  }
  li {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto 112px;
    align-items: center;
    gap: 0 20px;
    min-height: 58px;
    padding: 8px 0;
    border-top: 1px solid var(--line);
  }
  b {
    font-weight: 600;
    overflow-wrap: anywhere;
  }
  small {
    font-size: var(--t-13);
    color: var(--ink-3);
  }
  li > div > small {
    display: block;
  }
  .when {
    text-align: right;
  }
  .act {
    justify-self: end;
  }
  .unfit b {
    color: var(--ink-3);
  }
  /* A button without edges ends where its word does. */
  .unfit .act:has(:global(.button)) {
    margin-right: -11px;
  }
  .channel,
  .best {
    margin-left: 8px;
    font-size: var(--t-12);
    font-weight: 600;
    color: var(--warn);
  }
  .best {
    color: var(--ok);
  }
  .has {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    font-size: var(--t-13);
    font-weight: 600;
    color: var(--ok);
  }
  @media (max-width: 599px) {
    li {
      grid-template-columns: minmax(0, 1fr) auto;
      gap: 0 12px;
    }
    .when {
      display: none;
    }
  }
</style>
