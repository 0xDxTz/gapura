<script lang="ts">
  import { api, ApiError, type PasswordLink } from '$lib/api'
  import { fmt, t } from '$lib/i18n'
  import Button from '$ui/Button.svelte'
  import Dialog from '$ui/Dialog.svelte'
  import ErrorState from '$ui/ErrorState.svelte'
  import Skeleton from '$ui/Skeleton.svelte'
  import LinkHandover from './LinkHandover.svelte'

  /** Makes a link by which this person chooses a password. Mounted while it is open. */
  let { user, onclose }: { user: { id: string; username: string }; onclose: () => void } = $props()

  let link = $state.raw<PasswordLink | null>(null)
  let error = $state('')
  async function make() {
    try {
      link = await api.users.passwordLink(user.id)
      error = ''
    } catch (e) {
      error = e instanceof ApiError ? e.message : t('error.internal')
    }
  }
  void make()
</script>

<Dialog open title={t('users.link.title', { name: user.username })} width={560} {onclose}>
  {#if link}
    <LinkHandover username={user.username} {link} />
    <p>{t('users.link.until', { date: fmt.dateTime(link.expires_at) })}</p>
  {:else if error}
    <ErrorState message={error} retry={make} />
  {:else}
    <Skeleton height={60} />
  {/if}
  {#snippet actions()}<Button variant="primary" onclick={onclose}>{t('ui.done')}</Button>{/snippet}
</Dialog>

<style>
  p {
    margin-top: 14px;
    font-size: var(--t-13);
    color: var(--ink-2);
  }
</style>
