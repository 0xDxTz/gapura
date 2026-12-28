<script lang="ts">
  import Ticket from '@lucide/svelte/icons/ticket'
  import type { User } from '$lib/api'
  import { t } from '$lib/i18n'
  import { href } from '$lib/router/router.svelte'
  import { canCreateMore } from '$lib/server/limits'
  import QuotaMeter from '$lib/server/QuotaMeter.svelte'
  import Button from '$ui/Button.svelte'
  import EmptyState from '$ui/EmptyState.svelte'

  /** Why this person cannot create a server, and who can change that. */
  let { user }: { user: User } = $props()
</script>

{#if user.quota.servers}
  <EmptyState icon={Ticket} text={canCreateMore(user.quota, user.usage) ? t('create.spent') : t('create.full', { n: user.quota.servers })}>
    <div><QuotaMeter quota={user.quota} usage={user.usage} /></div>
    <Button href={href('home')}>{t('error.home')}</Button>
  </EmptyState>
{:else}
  <EmptyState icon={Ticket} text={t('create.denied')}>
    <Button href={href('home')}>{t('error.home')}</Button>
  </EmptyState>
{/if}

<style>
  div {
    width: min(320px, 100%);
    margin: 8px 0;
    text-align: left;
  }
</style>
