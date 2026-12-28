<script lang="ts">
  import { t } from '$lib/i18n'
  import { href, router } from '$lib/router/router.svelte'
  import PageHeader from '$ui/PageHeader.svelte'
  import Tabs from '$ui/Tabs.svelte'

  const tabs = $derived(
    ([['account', 'account.profile'], ['account.security', 'account.security'], ['account.keys', 'account.keys.tab']] as const).map(([name, label]) => ({
      href: href(name),
      label: t(label),
      current: router.is(name),
    })),
  )
</script>

<PageHeader title={t('nav.account')} />
<div><Tabs label={t('nav.account')} {tabs} /></div>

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
