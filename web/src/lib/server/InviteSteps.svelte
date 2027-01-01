<script lang="ts">
  import RotateCw from '@lucide/svelte/icons/rotate-cw'
  import { api, type Invite } from '$lib/api'
  import { Form } from '$lib/form.svelte'
  import { t } from '$lib/i18n'
  import type { LiveServer } from '$lib/live/servers.svelte'
  import { href } from '$lib/router/router.svelte'
  import Button from '$ui/Button.svelte'
  import Copy from '$ui/Copy.svelte'
  import Field from '$ui/Field.svelte'
  import FormError from '$ui/FormError.svelte'
  import TextInput from '$ui/TextInput.svelte'
  import { parts } from './joining'
  import { portWords } from './ports'
  import { power } from './power'

  /** What helps when friends cannot connect, the best first. Steps come from the panel, see api.Invite. */
  let { invite, admin, server, onchange }: { invite: Invite; admin: boolean; server: LiveServer; onchange: () => Promise<void> } = $props()

  const ports = $derived(portWords(invite.ports))
  /** Only an admin can change the node, so others learn whom to ask. */
  const FOR_ADMINS = ['open_ports', 'host', 'router', 'forward', 'firewall', 'provider', 'online', 'relay', 'relay_setup', 'relay_firewall', 'relay_look', 'relay_leave', 'rented']
  const may = (step: string) =>
    step === 'public_ip' || step === 'custom' ? server.can('settings.write') : step === 'restart' ? server.can('power') : admin || !FOR_ADMINS.includes(step)
  const mine = $derived(invite.steps.filter(may))
  const ask = $derived(mine.length < invite.steps.length)

  const opening = new Form()
  const open = opening.submit(async () => {
    await api.nodes.update(invite.node_id, { open_ports: true })
    await onchange()
  })
  const joining = new Form()
  const useRelay = (relay: boolean) => joining.submit(async () => {
    await api.servers.update(server.id, { relay })
    await onchange()
  })
  const reached = $derived(parts(invite.address))

  let custom = $state('')
  const entering = new Form()
  const enter = entering.submit(async () => {
    await api.servers.update(server.id, { public_address: custom })
    await onchange()
  })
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
        {:else if step === 'public_ip' && invite.public_ip}
          <p>{t('invite.step.public_ip.known')}</p>
          <div class="value"><Copy block value={invite.public_ip} name={t('invite.step.host')} /></div>
        {:else if step === 'custom'}
          <p>{t('invite.step.custom.text')} <a href="https://github.com/0xDxTz/gapura/blob/main/docs/tunnels.md" target="_blank" rel="noreferrer">{t('invite.step.custom.more')}</a></p>
        {:else if step === 'custom_look'}
          <p>{t('invite.step.custom_look.text', { port: String(invite.ports[0]?.port ?? ''), node: invite.node_name })}</p>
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
          <Button busy={joining.busy} onclick={useRelay(true)}>{t('invite.step.relay.do')}</Button>
        {:else if step === 'custom'}
          <form onsubmit={enter} novalidate>
            <FormError message={entering.message} />
            <Field label={t('settings.address')} hint={t('invite.step.custom.hint')} error={entering.fields.public_address}>
              <div class="enter">
                <TextInput bind:value={custom} mono autocomplete="off" autocapitalize="off" spellcheck={false} placeholder="play.example.com:25565" />
                <Button type="submit" busy={entering.busy} disabled={!custom.trim()}>{t('settings.address.save')}</Button>
              </div>
            </Field>
          </form>
        {:else if step === 'relay_leave'}
          <FormError message={joining.message} />
          <Button busy={joining.busy} onclick={useRelay(false)}>{t('invite.relay.stop')}</Button>
        {:else if step === 'public_ip'}
          <p class="after">{t('invite.step.public_ip.home')}</p>
          <Button href={href('server.settings', { id: server.id }, { variable: 'PUBLIC_IP' })}>{t('invite.step.public_ip.do')}</Button>
        {:else if step === 'restart'}
          <Button icon={RotateCw} busy={server.asked === 'restart'} onclick={() => power(server, 'restart')}>{t('power.restart')}</Button>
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
  .value,
  .after {
    margin-top: 8px;
  }
  .value {
    max-width: 260px;
  }
  form {
    max-width: 400px;
    margin-top: 10px;
  }
  .enter {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
    gap: 8px;
  }
  .row {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }
</style>
