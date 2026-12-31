<script lang="ts">
  import { api, type Invite } from '$lib/api'
  import { Form } from '$lib/form.svelte'
  import { t } from '$lib/i18n'
  import { href } from '$lib/router/router.svelte'
  import Button from '$ui/Button.svelte'
  import FormError from '$ui/FormError.svelte'
  import { parts } from './invitation'

  /** What helps when friends cannot connect, the best first. Steps come from the panel, see api.Invite. */
  let { invite, admin, server, onchange }: { invite: Invite; admin: boolean; server: string; onchange: () => Promise<void> } = $props()

  const WORDS = { tcp: 'TCP', udp: 'UDP', both: 'TCP + UDP' } as Record<string, string>
  const ports = $derived(invite.ports.map((p) => `${p.port} ${WORDS[p.protocol]}`).join(', '))
  /** Only an admin can change the node, so others learn whom to ask. */
  const FOR_ADMINS = ['open_ports', 'host', 'router', 'forward', 'firewall', 'provider', 'online', 'relay', 'relay_setup', 'relay_firewall', 'relay_look']
  const mine = $derived(invite.steps.filter((s) => admin || !FOR_ADMINS.includes(s)))
  const ask = $derived(mine.length < invite.steps.length)

  const opening = new Form()
  const open = opening.submit(async () => {
    await api.nodes.update(invite.node_id, { open_ports: true })
    await onchange()
  })
  const joining = new Form()
  const useRelay = joining.submit(async () => {
    await api.servers.update(server, { relay: true })
    await onchange()
  })
  const reached = $derived(parts(invite.address))
</script>

<section>
  <h3>{t('invite.steps')}</h3>
  <ol>
    {#each mine as step (step)}
      <li>
        <b>{t(`invite.step.${step}` as 'invite.step.friend')}</b>
        {#if step === 'forward'}
          <p>{t('invite.step.forward.text', { ports, ip: invite.local_ip || invite.node_name })}</p>
        {:else if step === 'firewall'}
          <p>{t('invite.step.firewall.text', { ports, node: invite.node_name })}</p>
        {:else if step === 'relay_firewall'}
          <p>{t('invite.step.relay_firewall.text', { port: reached.port, host: reached.host })}</p>
        {:else if step === 'port'}
          <p>{t('invite.step.port.text', { port: String(invite.problem_port ?? '') })}</p>
        {:else}
          <p>{t(`invite.step.${step}.text` as 'invite.step.friend.text')}</p>
        {/if}
        {#if step === 'open_ports'}
          <FormError message={opening.message} />
          <Button busy={opening.busy} onclick={open}>{t('invite.step.open_ports.do')}</Button>
        {:else if step === 'relay'}
          <FormError message={joining.message} />
          <Button busy={joining.busy} onclick={useRelay}>{t('invite.step.relay.do')}</Button>
        {:else if step === 'relay_setup' || step === 'relay_look'}
          <div class="row">
            <Button href={href('admin.settings.relay')}>{t('invite.step.relay.settings')}</Button>
            <Button href={href('admin.node', { id: invite.node_id })}>{t('invite.step.host.do')}</Button>
          </div>
        {:else if step === 'host'}
          <Button href={href('admin.node', { id: invite.node_id })}>{t('invite.step.host.do')}</Button>
        {/if}
      </li>
    {/each}
    {#if ask}
      <li>
        <b>{t('invite.step.ask')}</b>
        <p>{t('invite.step.ask.text')}</p>
      </li>
    {/if}
  </ol>
</section>

<style>
  h3 {
    margin-bottom: 8px;
    font-weight: 650;
  }
  ol {
    display: grid;
    gap: 14px;
    counter-reset: step;
  }
  li {
    position: relative;
    padding-left: 30px;
    counter-increment: step;
  }
  li::before {
    content: counter(step);
    position: absolute;
    left: 0;
    width: 20px;
    height: 20px;
    margin-top: 1px;
    border-radius: 6px;
    background: var(--raised);
    color: var(--ink-2);
    font-size: var(--t-12);
    font-weight: 600;
    line-height: 20px;
    text-align: center;
  }
  li:only-child {
    padding-left: 0;
  }
  li:only-child::before {
    content: none;
  }
  b {
    font-weight: 600;
  }
  p {
    color: var(--ink-2);
    overflow-wrap: anywhere;
  }
  li > :global(:is(a, button)),
  .row {
    margin-top: 8px;
  }
  .row {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }
</style>
