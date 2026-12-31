<script lang="ts">
  import { t } from '$lib/i18n'
  import { href, router } from '$lib/router/router.svelte'
  import PageHeader from '$ui/PageHeader.svelte'
  import Tabs from '$ui/Tabs.svelte'

  const tabs = $derived(
    ([['admin.settings', 'storage.tab'], ['admin.settings.databases', 'dbhosts.tab'], ['admin.settings.relay', 'relay.tab']] as const).map(([name, label]) => ({
      href: href(name),
      label: t(label),
      current: router.is(name),
    })),
  )
</script>

<svelte:head><title>{t('nav.settings')}</title></svelte:head>

<PageHeader title={t('nav.settings')} />
<div><Tabs label={t('nav.settings')} {tabs} /></div>

<style>
  div {
    margin: -12px 0 28px;
    border-bottom: 1px solid var(--line);
  }
  div > :global(nav) {
    margin: 0 -12px -1px;
    border-bottom-color: transparent;
  }
  @media (max-width: 719px) {
    div {
      margin: -8px 0 20px;
    }
  }
</style>
