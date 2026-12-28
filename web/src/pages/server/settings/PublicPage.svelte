<script lang="ts">
  import ExternalLink from '@lucide/svelte/icons/external-link'
  import { t } from '$lib/i18n'
  import Checkbox from '$ui/Checkbox.svelte'
  import Copy from '$ui/Copy.svelte'
  import Field from '$ui/Field.svelte'
  import TextInput from '$ui/TextInput.svelte'

  /** A page strangers may see: whether the server is on, and who plays if one wants. */
  interface Props {
    name: string
    value: { slug: string; show_players: boolean }
    /** What is saved; links only make sense to that. */
    saved: { slug: string; url: string }
    error?: string
    disabled: boolean
  }
  let { name, value = $bindable(), saved, error, disabled }: Props = $props()

  /** Switched on, with the address cleared to type another. */
  let kept = $state(false)
  const on = $derived(value.slug !== '' || kept)

  /** "Kampung Modded!" -> "kampung-modded" */
  const suggest = () => {
    const slug = name.normalize('NFKD').toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-+|-+$/g, '').slice(0, 40)
    return slug.length < 3 ? `server-${slug}`.replace(/-$/, '') : slug
  }
  function turn(wanted: boolean) {
    kept = wanted
    value = { ...value, slug: wanted ? saved.slug || suggest() : '' }
  }

  const start = $derived((saved.url || `${location.origin}/status/`).replace(/[^/]*$/, ''))
  const badge = $derived(`${new URL(saved.url || location.origin).origin}/api/public/status/${saved.slug}/badge.svg`)
  const snippet = $derived(`[![${name}](${badge})](${saved.url})`)
</script>

<div class="page">
  <Checkbox label={t('settings.public.on')} hint={t('settings.public.on.hint')} bind:checked={() => on, turn} />
  {#if on}
    <Field label={t('settings.public.address')} {error}>
      <div class="address">
        <span class="mono clip" aria-hidden="true"><i>{new URL(start).host}</i>{new URL(start).pathname}</span>
        <TextInput mono bind:value={() => value.slug, (slug) => (value = { ...value, slug: slug.toLowerCase().replaceAll(' ', '-') })} maxlength={40} autocomplete="off" autocapitalize="off" spellcheck={false} />
      </div>
    </Field>
    <Checkbox label={t('settings.public.players')} hint={t('settings.public.players.hint')} bind:checked={() => value.show_players, (show_players) => (value = { ...value, show_players })} />
    {#if saved.slug && saved.slug === value.slug}
      <div class="share">
        <Copy value={saved.url} />
        <!-- Another small site, not a page of the panel. -->
        <a href={saved.url} target="_blank" rel="noreferrer">{t('settings.public.open')}<ExternalLink size={14} /></a>
      </div>
      <div class="badge">
        <h3>{t('settings.public.badge')}</h3>
        <Copy block value={snippet} />
        <p>{t('settings.public.badge.text')}</p>
      </div>
    {:else if !disabled && value.slug}
      <p>{t('settings.public.save')}</p>
    {/if}
  {/if}
</div>

<style>
  .page {
    display: grid;
    gap: 16px;
  }
  .address {
    display: flex;
    align-items: center;
    min-width: 0;
  }
  .address span {
    display: flex;
    align-items: center;
    max-width: 56%;
    height: var(--control);
    padding: 0 10px 0 12px;
    border: 1px solid var(--edge);
    border-right: 0;
    border-radius: var(--r-control) 0 0 var(--r-control);
    background: var(--press);
    font-size: var(--t-13);
    color: var(--ink-2);
  }
  i {
    font-style: normal;
  }
  @media (max-width: 599px) {
    i {
      display: none;
    }
  }
  .address :global(input) {
    flex: 1;
    border-radius: 0 var(--r-control) var(--r-control) 0;
  }
  .share {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px 20px;
  }
  .share :global(button) {
    color: var(--ink);
  }
  a {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    font-weight: 600;
  }
  .badge {
    display: grid;
    gap: 6px;
  }
  h3 {
    font-size: var(--t-13);
    font-weight: 600;
  }
  p {
    font-size: var(--t-13);
    color: var(--ink-2);
  }
</style>
