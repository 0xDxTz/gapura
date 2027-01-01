<script lang="ts">
  import Globe from '@lucide/svelte/icons/globe'
  import TriangleAlert from '@lucide/svelte/icons/triangle-alert'
  import { ApiError, type WorldPreview } from '$lib/api'
  import { fmt, i18n, t } from '$lib/i18n'
  import { href } from '$lib/router/router.svelte'
  import Button from '$ui/Button.svelte'
  import Checkbox from '$ui/Checkbox.svelte'
  import Fold from '$ui/Fold.svelte'
  import FormError from '$ui/FormError.svelte'
  import Notice from '$ui/Notice.svelte'
  import Progress from './Progress.svelte'
  import type { WorldChoice } from './world.svelte'

  interface Props {
    world: WorldChoice
    template: string
    /** Whether the server will check Minecraft accounts. */
    accounts: boolean
    packs: boolean
    loader: boolean
    errors: Record<string, string>
  }
  let { world, template, accounts, packs = $bindable(), loader = $bindable(), errors }: Props = $props()

  let chooser = $state<HTMLInputElement>()
  let removing = $state(false)

  const target = $derived(world.preview?.targets.find((x) => x.template_id === template))
  const problem = $derived(target?.problem)
  const failure = $derived(world.error === 'big' ? t('world.too_big', { size: fmt.bytes(world.file!.size), max: fmt.bytes(world.is!.max_bytes) }) : world.error)
  const list = (names: string[], all: number) => {
    const text = names.map((n) => `“${n}”`).join(', ')
    return all > names.length ? t('world.left.more', { names: text, n: all - names.length }) : text
  }
  const facts = (p: WorldPreview) =>
    [
      t('world.version', { version: p.version }),
      p.last_played && t('world.played', { date: fmt.date(p.last_played) }),
      target && t('world.size', { size: fmt.bytes(target.size_bytes) }),
      p.hardcore && t('world.hardcore'),
    ].filter(Boolean)
  const dimensions = (p: WorldPreview) =>
    t(p.nether && p.end ? 'world.dimensions.all' : p.nether ? 'world.dimensions.nether' : p.end ? 'world.dimensions.end' : 'world.dimensions.only')
  const keep = $derived(world.preview ? (accounts ? world.preview.players.by_account : world.preview.players.by_name) : 0)
  const lose = $derived(world.preview ? (accounts ? world.preview.players.by_name : world.preview.players.by_account) : 0)

  function chosen() {
    const file = chooser?.files?.[0]
    // The same file again is a new try.
    if (chooser) chooser.value = ''
    if (!file) return
    packs = loader = false
    void world.upload(file)
  }
  async function remove() {
    removing = true
    try {
      await world.remove()
    } catch (e) {
      world.error = e instanceof ApiError ? e.message : t('error.internal')
      world.again = false
    } finally {
      removing = false
    }
  }
</script>

<section aria-labelledby="world-title">
  <input bind:this={chooser} type="file" accept=".zip,application/zip" hidden onchange={chosen} />
  <h2 id="world-title"><Globe size={18} strokeWidth={1.9} />{t('world.title')}</h2>

  {#if world.uploading}
    <Progress
      label={t(world.looking ? 'world.looking' : 'world.uploading', { name: world.file!.name })}
      share={world.looking ? -1 : world.sent / Math.max(1, world.file!.size)}
      text={t('world.sent', { sent: fmt.bytes(world.sent), total: fmt.bytes(world.file!.size) })}
    >
      <Button size="small" onclick={() => world.cancelUpload()}>{t('world.cancel')}</Button>
    </Progress>
  {:else if world.preview}
    {const p = $derived(world.preview)}
    {#if world.changed}
      <Notice icon={TriangleAlert} tone="warn" title={t('world.changed')}><p>{t('world.changed.text')}</p></Notice>
    {/if}
    {#if world.error}<FormError message={failure} />{/if}
    {#if world.is?.error}
      <Notice icon={TriangleAlert} tone="bad" title={t('world.run.failed')}><p>{i18n.server(world.is.error)}</p></Notice>
    {/if}
    <div class="name">
      <b>{p.name || t('world.nameless')}</b>
      <p class="num">{facts(p).join(' · ')}</p>
    </div>
    {#if problem}
      <Notice icon={TriangleAlert} tone="bad" title={i18n.server(problem)}>
        {#snippet actions()}
          {#if template !== 'minecraft-vanilla' && !p.targets.find((x) => x.template_id === 'minecraft-vanilla')?.problem}
            <Button href={href('server.create', undefined, { template: 'minecraft-vanilla' })}>{t('world.vanilla')}</Button>
          {/if}
        {/snippet}
      </Notice>
    {:else}
      <p>{t('world.keeps', { version: p.version })} {t('world.settings')}</p>
    {/if}
    <dl>
      <dt>{t('world.dimensions')}</dt>
      <dd>{dimensions(p)}</dd>
      <dt>{t('world.players')}</dt>
      <dd>
        {#if keep}<p>{t(accounts ? 'world.players.keep' : 'world.players.keep.names', { n: keep })}</p>{/if}
        {#if lose}<p>{t(accounts ? 'world.players.lose.on' : 'world.players.lose.off', { n: lose })}</p>{/if}
        {#if !keep && !lose}<p>{t('world.players.none')}</p>{/if}
        {#if p.players.owner === 'lost'}<p>{t('world.players.owner')}</p>{/if}
      </dd>
      <dt>{t('world.left')}</dt>
      <dd>
        <p>{t('world.left.text')}</p>
        <p>{t('world.left.mods')}</p>
        {#if p.left_out_count}<p class="names">{t('world.left.found', { names: list(p.left_out, p.left_out_count) })}</p>{/if}
      </dd>
      {#if p.data_pack_count}
        <dt>{t('world.packs', { n: p.data_pack_count })}</dt>
        <dd>
          <p class="names">{list(p.data_packs, p.data_pack_count)}</p>
          <Checkbox bind:checked={packs} label={t('world.packs.accept')} hint={t('world.packs.text')} aria-invalid={!!errors.accept_data_packs || undefined} />
          {#if errors.accept_data_packs}<p class="wrong" role="alert">{errors.accept_data_packs}</p>{/if}
        </dd>
      {/if}
      {#if p.loader}
        <dt>Mods</dt>
        <dd>
          <p>{t('world.loader.text', { loader: p.loader })}</p>
          <Checkbox bind:checked={loader} label={t('world.loader.accept')} aria-invalid={!!errors.accept_loader || undefined} />
          {#if errors.accept_loader}<p class="wrong" role="alert">{errors.accept_loader}</p>{/if}
        </dd>
      {/if}
    </dl>
    <p class="hint">{t('world.keep', { date: fmt.dateTime(world.is!.expires_at!) })}</p>
    <div class="ways">
      <Button onclick={() => chooser?.click()}>{t('world.choose.other')}</Button>
      <Button variant="quiet" busy={removing} onclick={remove}>{t('world.remove')}</Button>
    </div>
  {:else}
    <p>{t('world.text')}</p>
    {#if world.error}
      <FormError message={failure} />
    {/if}
    <div class="ways">
      {#if world.error && world.again && world.file}
        <Button onclick={() => world.upload(world.file!)}>{t('ui.retry')}</Button>
        <Button variant="quiet" onclick={() => chooser?.click()}>{t('world.choose.other')}</Button>
      {:else}
        <Button onclick={() => chooser?.click()}>{t(world.error ? 'world.choose.other' : 'world.choose')}</Button>
      {/if}
    </div>
    <Fold title={t('world.help')}>
      <ul>
        <li>{t('world.help.single')}</li>
        <li>{t('world.help.aternos')}</li>
        <li>{t('world.help.server')}</li>
      </ul>
    </Fold>
  {/if}
</section>

<style>
  section {
    display: grid;
    gap: 14px;
    padding: 22px 24px 26px;
  }
  h2 {
    display: flex;
    align-items: center;
    gap: 9px;
    font-size: var(--t-16);
    font-weight: 650;
  }
  h2 :global(svg) {
    flex: none;
    color: var(--ink-3);
  }
  p,
  li {
    max-width: 70ch;
    color: var(--ink-2);
  }
  .name b {
    font-size: var(--t-16);
    font-weight: 650;
    overflow-wrap: anywhere;
  }
  .hint {
    font-size: var(--t-13);
  }
  dl {
    display: grid;
    grid-template-columns: 130px minmax(0, 1fr);
    gap: 12px 20px;
  }
  dt {
    font-weight: 600;
  }
  dd {
    display: grid;
    gap: 4px;
    margin: 0;
    color: var(--ink-2);
  }
  dd :global(label) {
    color: var(--ink);
  }
  .wrong {
    margin-left: 28px;
    font-size: var(--t-13);
    color: var(--bad);
  }
  .names {
    overflow-wrap: anywhere;
  }
  .ways {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }
  ul {
    display: grid;
    gap: 8px;
    padding-left: 18px;
    list-style: disc;
  }
  @media (max-width: 599px) {
    section {
      padding: 18px 16px 22px;
    }
    dl {
      grid-template-columns: minmax(0, 1fr);
      gap: 2px;
    }
    dd + dt {
      margin-top: 12px;
    }
  }
</style>
