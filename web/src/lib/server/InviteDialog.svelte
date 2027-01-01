<script lang="ts">
  import CircleCheck from '@lucide/svelte/icons/circle-check'
  import CircleHelp from '@lucide/svelte/icons/circle-help'
  import Hourglass from '@lucide/svelte/icons/hourglass'
  import Moon from '@lucide/svelte/icons/moon'
  import Share from '@lucide/svelte/icons/share-2'
  import TriangleAlert from '@lucide/svelte/icons/triangle-alert'
  import { api, ApiError, type Invite } from '$lib/api'
  import { copy } from '$lib/clipboard'
  import { Form } from '$lib/form.svelte'
  import { i18n, t } from '$lib/i18n'
  import { events } from '$lib/live/events.svelte'
  import type { OpenServer } from '$lib/live/server.svelte'
  import { session } from '$lib/live/session.svelte'
  import { href } from '$lib/router/router.svelte'
  import { power } from '$lib/server/power'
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
  import JoinChecks from './JoinChecks.svelte'
  import JoinHow from './JoinHow.svelte'
  import { addresses, bedrockVersion, guideFor, parts, portIsGuess, PUBLIC_ADDRESS, relayNote, troubleOf, type Facts, type Place } from './joining'
  import WhoJoins from './WhoJoins.svelte'

  /** How to join, what to send to friends, and an honest answer to whether they can connect. */
  let { server, onclose }: { server: OpenServer; onclose: () => void } = $props()
  const live = $derived(server.live!)

  let invite = $state.raw<Invite | null>(null)
  let error = $state.raw<ApiError | null>(null)
  let tongue = $state<Tongue>(i18n.locale)
  let copied = $state(false)
  const admin = $derived(session.admin)

  const guide = $derived(guideFor(invite?.game ?? ''))
  const known = $derived(invite && !invite.wait ? addresses(invite) : {})
  /** Those at home first while nobody else could join anyway. */
  let chosen = $state<Place | null>(null)
  const place = $derived<Place>(!invite || !known.home ? 'away' : (chosen ?? (known.away ? 'away' : 'home')))
  const address = $derived(known[place] ?? '')
  const typed = $derived(guide.apart && address ? parts(address) : null)
  /** What the game itself says; anything else is not known. */
  const list = $derived(invite?.allow_list === 'on' || invite?.allow_list === 'off' ? invite.allow_list : null)
  const sleeps = $derived(!!server.detail?.sleep_supported && server.detail.sleep_minutes > 0)
  /** Shown wherever the player is: a way in that stays open is the owner's business either way. */
  const relay = $derived(invite && relayNote(invite, place === 'away' && invite.reach !== 'proven'))
  const message = $derived(invite && address ? invitation(tongue, live.info.name, { ...invite, address }, place, { listed: list === 'on', sleeps }) : '')

  const facts = $derived.by((): Facts => {
    const settings = server.detail?.variables ?? {}
    const players = live.stats?.players
    return {
      place, guide, players,
      port: Number(parts(address || invite!.address).port),
      up: invite!.up,
      answers: players ? true : server.silent ? false : undefined,
      trouble: troubleOf(invite!),
      invitedOnly: list ? list === 'on' : [settings.WHITELIST, settings.ALLOWLIST].includes('true'),
    }
  })

  function show(found: Invite) {
    invite = { ...found, version: found.version || (/bedrock/i.test(found.game) ? bedrockVersion(server.console.lines) : '') }
  }
  async function load() {
    try {
      show(await api.servers.invite(server.id))
      error = null
    } catch (e) {
      if (!(e instanceof ApiError)) throw e
      error = e
    }
  }

  /** After a step of the list. Settings may have changed, too. */
  const changed = async () => void (await Promise.all([load(), server.reload()]))

  // The panel may be able to look from outside. It costs a moment, so the answer comes in two steps.
  const checking = new Form()
  const check = checking.submit(async () => {
    show(await api.servers.checkInvite(server.id))
  })
  $effect(() =>
    untrack(() => {
      void load().then(() => {
        if (invite?.checkable && invite.up && invite.reach !== 'proven') void check()
      })
      const off = [
        events.on((frame) => {
          if (frame.server_id === server.id && /^(network|state|server_created)$/.test(frame.type)) void load()
        }),
        events.onResync(() => void load()),
      ]
      return () => off.forEach((stop) => stop())
    }),
  )

  const relaying = new Form()
  const leave = relaying.submit(async () => {
    await api.servers.update(server.id, { relay: false })
    await changed()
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
  {:else if invite.wait}
    <div class="stack">
      <Notice icon={Hourglass} title={t('invite.wait')}><p>{t(`invite.wait.${invite.wait}` as 'invite.wait.world')}</p></Notice>
    </div>
  {:else}
    <div class="stack">
      {#if known.home}
        <div class="place">
          <Segmented
            label={t('join.where')}
            bind:value={() => place, (v) => (chosen = v)}
            options={[
              { value: 'home', label: t('join.home') },
              { value: 'away', label: t('join.away') },
            ]}
          />
          <p>{t(place === 'home' ? 'join.home.text' : 'join.away.text')}</p>
        </div>
      {/if}

      {#if typed}
        <dl class="apart">
          <div><dt>{t('join.address')}</dt><dd><Copy block value={typed.host} name={t('join.address')} /></dd></div>
          <div><dt>{t('join.port')}</dt><dd><Copy block value={typed.port} name={t('join.port')} /></dd></div>
        </dl>
      {:else if address}
        <dl><div><dt>{t('join.address')}</dt><dd><Copy block value={address} name={t('join.address')} /></dd></div></dl>
      {/if}

      <div class={{ silent: place === 'home' && invite.up && !server.silent && !checking.message }} aria-live="polite">
        {#if !invite.up}
          <Notice icon={Moon} title={t('invite.stopped')}>
            <p>{t('invite.stopped.text')}</p>
            {#snippet actions()}
              {#if live.can('power') && (live.phase === 'offline' || live.phase === 'crashed')}
                <Button busy={live.asked === 'start'} onclick={() => power(live, 'start')}>{t('power.start')}</Button>
              {/if}
            {/snippet}
          </Notice>
        {:else if server.silent}
          <Notice icon={TriangleAlert} tone="warn" title={t('notice.silent')}>
            <p>{t('notice.silent.body', { port: String(live.info.ports[0]?.port ?? '') })}</p>
          </Notice>
        {:else if place === 'home'}
          <!-- Nothing stands between them and the server but what the list below names. -->
        {:else if invite.reach === 'proven' && invite.proof}
          <Notice icon={CircleCheck} tone="ok" title={t('invite.proven')}>
            <p>{t(invite.proof.kind === 'checked' ? 'invite.proven.checked' : 'invite.proven.joined')} <Time at={invite.proof.at} />.</p>
          </Notice>
        {:else if invite.reach === 'unlikely'}
          <Notice icon={TriangleAlert} tone="warn" title={t('invite.unlikely')}>
            <p>{t(`invite.problem.${invite.problem}` as 'invite.problem.lan')}</p>
          </Notice>
        {:else}
          <Notice icon={CircleHelp} title={t(checking.busy ? 'invite.checking' : invite.problem === 'searching' ? 'invite.searching' : invite.problem === 'relay_connecting' ? 'invite.connecting' : invite.problem === 'public_ip_restart' ? 'notice.restart' : invite.way === 'custom' ? 'invite.custom' : 'invite.unverified')}>
            <p>
              {#if invite.problem === 'searching'}{t('invite.problem.searching')}
              {:else if invite.problem === 'relay_connecting'}{t('invite.problem.relay_connecting')}
              {:else if invite.problem === 'public_ip_restart'}{t('invite.problem.public_ip_restart')}
              {:else if invite.way === 'custom'}{t(invite.problem ? (`invite.problem.${invite.problem}` as 'invite.problem.custom_game') : 'invite.custom.text')}
              {:else if invite.way === 'router'}{t('invite.unverified.router')}
              {:else}{t('invite.unverified.text')}{/if}
            </p>
          </Notice>
        {/if}
        {#if checking.message}<div class="failed"><FormError message={checking.message} /></div>{/if}
      </div>

      <!-- Before the steps, so that nobody copies the message without having seen it. -->
      {#if list && address}<WhoJoins {server} guide={guide.id} {list} />{/if}

      {#if place === 'away'}
        {#if invite.reach !== 'proven' && invite.steps.length}
          <InviteSteps {invite} {admin} server={live} onchange={changed} />
        {/if}
        {#if !address}<p class="note">{t('join.away.none')}</p>{/if}
        {#if invite.way === 'router' && invite.reach !== 'unlikely'}<p class="note">{t('invite.changes')}</p>{/if}
        {#if live.can('settings.write') && (invite.way === 'custom' || (guide.id !== 'bedrock' && invite.reach !== 'proven' && !invite.steps.includes('custom')))}
          <p class="note">
            {t(invite.way === 'custom' ? 'invite.custom.note' : 'invite.custom.offer')}
            {#if invite.way === 'custom' && portIsGuess(guide, server.detail?.public_address ?? '', facts.port)}
              {t('settings.address.port', { port: String(facts.port), usual: String(guide.usual) })}
            {/if}
            <a href={href('server.settings', { id: server.id }, { variable: PUBLIC_ADDRESS })}>{t(invite.way === 'custom' ? 'invite.custom.change' : 'invite.custom.enter')}</a>
          </p>
        {/if}
      {/if}

      {#if relay}
        {const beside = $derived(invite.beside_relay)}
        <div class="note">
          {#if relay === 'also'}
            <p>{beside?.address && !beside.problem ? t('invite.relay.also.at', { address: beside.address }) : t('invite.relay.also')}</p>
            {#if beside?.problem}<p>{t(`invite.problem.${beside.problem}` as 'invite.problem.relay_down')}</p>{/if}
          {:else}
            <p>{t(invite.problem === 'relay_game' ? 'invite.problem.relay_game' : 'invite.relay.note')}</p>
          {/if}
          {#if admin}
            <FormError message={relaying.message} />
            <Button size="small" busy={relaying.busy} onclick={leave}>{t('invite.relay.stop')}</Button>
          {/if}
        </div>
      {/if}

      {#if address}
        <JoinHow {guide} />
        <div class="message">
          <div class="head">
            <h3>{t('invite.message')}</h3>
            <Segmented label={t('invite.language')} bind:value={tongue} options={TONGUES} />
          </div>
          <p class="text" lang={tongue}>{message}</p>
        </div>
      {/if}
      {#if address || facts.trouble}<JoinChecks {facts} {invite} />{/if}
    </div>
  {/if}
  {#snippet actions()}
    {#if invite?.wait}
      <Button onclick={onclose}>{t('ui.close')}</Button>
    {:else}
      {#if invite?.checkable && invite.up && place === 'away'}
        <Button busy={checking.busy} onclick={check}>{t('invite.check')}</Button>
      {/if}
      {#if sharing}<Button icon={Share} disabled={!message} onclick={share}>{t('invite.share')}</Button>{/if}
      <Button variant="primary" disabled={!message} onclick={take}>{t(copied ? 'invite.copied' : 'invite.copy')}</Button>
      <span class="sr" aria-live="polite">{copied ? t('invite.copied') : ''}</span>
    {/if}
  {/snippet}
</Dialog>

<style>
  .stack {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 18px;
    padding-top: 6px;
  }
  .place {
    display: grid;
    gap: 8px;
  }
  .place p {
    font-size: var(--t-13);
    color: var(--ink-2);
  }
  dl {
    display: grid;
    gap: 10px;
  }
  .apart {
    grid-template-columns: minmax(0, 1fr) 116px;
  }
  dt {
    margin-bottom: 4px;
    font-size: var(--t-13);
    font-weight: 600;
    color: var(--ink-2);
  }
  /* Large enough to be read out to somebody across the table. */
  dd :global(.mono) {
    font-size: var(--t-16);
  }
  /* Stays in the page while empty, or what appears in it would not be read aloud. */
  .silent {
    margin-top: -18px;
  }
  .failed {
    margin-top: 10px;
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
