<script lang="ts">
  import CircleCheck from '@lucide/svelte/icons/circle-check'
  import CircleHelp from '@lucide/svelte/icons/circle-help'
  import TriangleAlert from '@lucide/svelte/icons/triangle-alert'
  import type { Invite } from '$lib/api'
  import { t } from '$lib/i18n'
  import Fold from '$ui/Fold.svelte'
  import { checks, type Check, type Facts } from './joining'
  import { portWords } from './ports'

  /** What to go through when somebody cannot join. */
  let { facts, invite }: { facts: Facts; invite: Invite } = $props()

  const list = $derived(checks(facts))
  const port = $derived(String(facts.port))
  /** A relay or a tunnel has ports of its own. */
  const here = $derived(String(invite.ports[0]?.port ?? facts.port))
  const ICONS = { ok: CircleCheck, bad: TriangleAlert, look: CircleHelp }
  const SAID = { ok: 'join.ok', bad: 'join.problem', look: 'join.check' } as const

  function words({ id, state }: Check): [title: string, text?: string] {
    const { guide, players } = facts
    switch (id) {
      case 'up':
        return state === 'ok' ? [t('join.up.ok')] : [t('join.up.bad'), t('join.up.bad.text')]
      case 'answers':
        return state === 'ok' ? [t('join.answers.ok', { port: here })] : [t('join.answers.bad', { port: here }), t('join.answers.bad.text')]
      case 'public_ip':
      case 'public_ip_changed':
        return [t(`join.${id}`), t('join.public_ip.text')]
      case 'custom_game':
        return [t('join.custom_game'), t('join.custom_game.text')]
      case 'relay_game':
        return [t('join.relay_game'), t('join.relay_game.text')]
      case 'full':
        return [t('join.full'), t('join.full.text', { online: players!.online, max: players!.max })]
      case 'invited':
        return [t('join.invited'), t('join.invited.text', { command: guide.id === 'bedrock' ? 'allowlist add NAME' : 'whitelist add NAME' })]
      case 'version':
        return [t('join.version'), invite.version ? t('join.version.known', { version: invite.version }) : t('join.version.text')]
      case 'edition':
        return guide.id === 'bedrock' ? [t('join.edition.bedrock'), t('join.edition.bedrock.text')] : [t('join.edition.java'), t('join.edition.java.text')]
      case 'port':
        return [t('join.port.title', { port }), t('join.port.text', { port, usual: String(guide.usual) })]
      case 'account':
        return [t('join.account'), t('join.account.text')]
      case 'wifi':
        return [t('join.wifi'), t('join.wifi.text')]
      case 'firewall':
        return [t('join.firewall'), t('join.firewall.text', { ports: portWords(invite.ports) })]
    }
  }
</script>

<Fold title={t('join.checks')} text={t('join.checks.text')}>
  <ul>
    {#each list as check (check.id)}
      {const Icon = $derived(ICONS[check.state])}
      {const [title, text] = $derived(words(check))}
      <li class={check.state}>
        <Icon size={18} strokeWidth={1.9} aria-hidden="true" />
        <div>
          <b><span class="sr">{t(SAID[check.state])} </span>{title}</b>
          {#if text}<p>{text}</p>{/if}
        </div>
      </li>
    {/each}
  </ul>
</Fold>

<style>
  ul {
    display: grid;
    gap: 14px;
  }
  li {
    display: grid;
    grid-template-columns: 18px minmax(0, 1fr);
    gap: 12px;
  }
  li > :global(svg) {
    margin-top: 1px;
    color: var(--ink-3);
  }
  .ok > :global(svg) {
    color: var(--ok);
  }
  .bad > :global(svg) {
    color: var(--warn);
  }
  b {
    font-weight: 600;
  }
  p {
    color: var(--ink-2);
    overflow-wrap: anywhere;
  }
</style>
