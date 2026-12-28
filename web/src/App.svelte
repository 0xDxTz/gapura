<script lang="ts">
  import { ApiError } from '$lib/api'
  import { t } from '$lib/i18n'
  import { session } from '$lib/live/session.svelte'
  import { router, type Route } from '$lib/router/router.svelte'
  import ConfirmDialog from '$ui/ConfirmDialog.svelte'
  import EmptyState from '$ui/EmptyState.svelte'
  import ErrorState from '$ui/ErrorState.svelte'
  import Toasts from '$ui/Toasts.svelte'
  import ServerFrame from './frame/ServerFrame.svelte'
  import Shell from './frame/Shell.svelte'
  import { routes } from './routes'

  let failure = $state('')

  async function boot() {
    try {
      await session.boot()
      failure = ''
    } catch (e) {
      failure = e instanceof ApiError ? e.message : t('error.internal')
    }
  }
  void boot()
  void router.start()

  const view = $derived(router.view)
  const route = $derived<Route | null>(view.name ? routes[view.name] : null)
  const allowed = $derived(!route || !route.admin || session.admin)
</script>

<svelte:head><title>{session.brand}</title></svelte:head>

{#if failure}
  <main class="alone"><ErrorState message={failure} retry={boot} /></main>
{:else if route?.frame === 'bare' && view.page}
  <view.page />
{:else if session.ready}
  {#if session.needsSetup}
    {#await import('./pages/Setup.svelte') then { default: Setup }}<Setup />{/await}
  {:else if !session.user}
    {#await import('./pages/SignIn.svelte') then { default: SignIn }}<SignIn />{/await}
  {:else if router.started}
    <Shell>
      {#if !view.page || !allowed}
        <div class="page">
          <EmptyState text={t('error.page')}><a href={router.home}>{t('error.home')}</a></EmptyState>
        </div>
      {:else if route?.frame === 'server'}
        {#key view.params.id}
          <ServerFrame id={view.params.id!}><view.page {...view.params} /></ServerFrame>
        {/key}
      {:else}
        <div class="page"><view.page {...view.params} /></div>
      {/if}
    </Shell>
  {/if}
{/if}

<ConfirmDialog />
<Toasts />

<style>
  .alone {
    max-width: 520px;
    margin: 20vh auto;
    padding: 16px;
  }
  .page {
    width: 100%;
    max-width: 1240px;
    margin: 0 auto;
    padding: 36px var(--gutter) 64px;
  }
  @media (max-width: 899px) {
    .page {
      padding-top: 20px;
    }
  }
</style>
