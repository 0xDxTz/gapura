<script lang="ts">
  import CircleCheck from '@lucide/svelte/icons/circle-check'
  import CircleHelp from '@lucide/svelte/icons/circle-help'
  import Moon from '@lucide/svelte/icons/moon'
  import Share from '@lucide/svelte/icons/share-2'
  import TriangleAlert from '@lucide/svelte/icons/triangle-alert'
  import { api, ApiError, type Invite } from '$lib/api'
  import { copy } from '$lib/clipboard'
  import { Form } from '$lib/form.svelte'
  import { i18n, t } from '$lib/i18n'
  import { events } from '$lib/live/events.svelte'
  import type { LiveServer } from '$lib/live/servers.svelte'
  import { session } from '$lib/live/session.svelte'
  import Button from '$ui/Button.svelte'
  import Copy from '$ui/Copy.svelte'
  import Dialog from '$ui/Dialog.svelte'
  import ErrorState from '$ui/ErrorState.svelte'
  import FormError from '$ui/FormError.svelte'
  import Notice from '$ui/Notice.svelte'
  import Segmented from '$ui/Segmented.svelte'
  import Skeleton from '$ui/Skeleton.svelte'
  import Time from '$ui/Time.svelte'
  import { untrack } from 'svelte'
  import { invitation, TONGUES, type Tongue } from './invitation'
  import InviteSteps from './InviteSteps.svelte'

  /** What to send to friends, and an honest answer to whether they can connect. */
  let { server, onclose }: { server: LiveServer; onclose: () => void } = $props()

  let invite = $state.raw<Invite | null>(null)
  let error = $state.raw<ApiError | null>(null)
  let tongue = $state<Tongue>(i18n.locale)
  let copied = $state(false)
  const admin = $derived(session.admin)
  const message = $derived(invite ? invitation(tongue, server.info.name, invite) : '')
  const home = $derived(
    invite?.local_ip && invite.way !== 'local' && invite.ports[0] ? `${invite.local_ip}:${invite.ports[0].port}` : '',
  )

  async function load() {
    try {
      invite = await api.servers.invite(server.id)
      error = null
    } catch (e) {
      if (!(e instanceof ApiError)) throw e
      error = e
    }
  }

  // The panel may be able to look from outside. It costs a moment, so the answer comes in two steps.
  const checking = new Form()
  const check = checking.submit(async () => {
    invite = await api.servers.checkInvite(server.id)
  })
  $effect(() =>
    untrack(() => {
      void load().then(() => {
        if (invite?.checkable && invite.up && invite.reach !== 'proven') void check()
      })
      const off = [
        events.on((frame) => {
          if (frame.server_id === server.id && (frame.type === 'network' || frame.type === 'state')) void load()
        }),
        events.onResync(() => void load()),
      ]
      return () => off.forEach((stop) => stop())
    }),
  )

  const relaying = new Form()
  const leave = relaying.submit(async () => {
    await api.servers.update(server.id, { relay: false })
    await load()
  })

  let timer: ReturnType<typeof setTimeout>
  async function take() {
    copied = await copy(message)
    clearTimeout(timer)
    timer = setTimeout(() => (copied = false), 2000)
  }

  const sharing = typeof navigator.share === 'function' && matchMedia('(hover: none)').matches
  const share = () => navigator.share({ text: message }).catch(() => {}) // closing the sheet is no error
</script>

<Dialog open title={t('invite.title')} width={560} {onclose}>
  {#if error && !invite}
    <ErrorState message={error.message} retry={load} />
  {:else if !invite}
    <Skeleton height={96} count={2} gap={14} />
  {:else}
    <div class="stack">
      <div class="message">
        <div class="head">
          <h3>{t('invite.message')}</h3>
          <Segmented label={t('invite.language')} bind:value={tongue} options={TONGUES} />
        </div>
        <p class="text" lang={tongue}>{message}</p>
      </div>

      <div aria-live="polite">
        {#if !invite.up}
          <Notice icon={Moon} title={t('invite.stopped')}><p>{t('invite.stopped.text')}</p></Notice>
        {:else if invite.reach === 'proven' && invite.proof}
          <Notice icon={CircleCheck} tone="ok" title={t('invite.proven')}>
            <p>{t(invite.proof.kind === 'checked' ? 'invite.proven.checked' : 'invite.proven.joined')} <Time at={invite.proof.at} />.</p>
          </Notice>
        {:else if invite.reach === 'unlikely'}
          <Notice icon={TriangleAlert} tone="warn" title={t('invite.unlikely')}>
            <p>{t(`invite.problem.${invite.problem}` as 'invite.problem.lan')}</p>
          </Notice>
        {:else}
          <Notice icon={CircleHelp} title={t(checking.busy ? 'invite.checking' : invite.problem === 'searching' ? 'invite.searching' : invite.problem === 'relay_connecting' ? 'invite.connecting' : 'invite.unverified')}>
            <p>
              {#if invite.problem === 'searching'}{t('invite.problem.searching')}
              {:else if invite.problem === 'relay_connecting'}{t('invite.problem.relay_connecting')}
              {:else if invite.way === 'router'}{t('invite.unverified.router')}
              {:else}{t('invite.unverified.text')}{/if}
            </p>
          </Notice>
        {/if}
      </div>
      <FormError message={checking.message} />

      {#if invite.reach !== 'proven' && invite.steps.length}
        <InviteSteps {invite} {admin} server={server.id} onchange={load} />
      {/if}
      {#if invite.way === 'router' && invite.reach !== 'unlikely'}<p class="note">{t('invite.changes')}</p>{/if}
      {#if invite.relay}
        <div class="note">
          <p>{t('invite.relay.note')}</p>
          {#if admin}
            <FormError message={relaying.message} />
            <Button size="small" busy={relaying.busy} onclick={leave}>{t('invite.relay.stop')}</Button>
          {/if}
        </div>
      {/if}
      {#if home}<p class="note">{t('invite.home')} <Copy value={home} /></p>{/if}
    </div>
  {/if}
  {#snippet actions()}
    {#if invite?.checkable && invite.up}
      <Button busy={checking.busy} onclick={check}>{t('invite.check')}</Button>
    {/if}
    {#if sharing}<Button icon={Share} disabled={!invite} onclick={share}>{t('invite.share')}</Button>{/if}
    <Button variant="primary" disabled={!invite} onclick={take}>{t(copied ? 'invite.copied' : 'invite.copy')}</Button>
    <span class="sr" aria-live="polite">{copied ? t('invite.copied') : ''}</span>
  {/snippet}
</Dialog>

<style>
  .stack {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 18px;
    padding-top: 6px;
  }
  .message {
    border: 1px solid var(--line);
    border-radius: var(--r-control);
  }
  .head {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 6px 12px;
    padding: 8px 8px 8px 14px;
    border-bottom: 1px solid var(--line);
  }
  h3 {
    font-size: var(--t-13);
    font-weight: 600;
    color: var(--ink-2);
  }
  .text {
    padding: 14px;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
    user-select: all;
  }
  .note {
    font-size: var(--t-13);
    color: var(--ink-2);
  }
  .note > :global(button) {
    margin-top: 8px;
  }
</style>
