<script lang="ts">
  import { api, type Node } from '$lib/api'
  import { Form } from '$lib/form.svelte'
  import { t } from '$lib/i18n'
  import Button from '$ui/Button.svelte'
  import Copy from '$ui/Copy.svelte'
  import FormError from '$ui/FormError.svelte'
  import Panel from '$ui/Panel.svelte'
  import Switch from '$ui/Switch.svelte'
  import { nodes } from './live.svelte'
  import RelayCode from './RelayCode.svelte'

  /** How players from the internet get to this machine. */
  let { node }: { node: Node } = $props()

  const router = $derived(node.network?.router)
  let coding = $state(false)
  const form = new Form()
  async function set(on: boolean) {
    await form.run(() => api.nodes.update(node.id, { open_ports: on }))
    await nodes.load() // also puts the switch back when it failed
  }
</script>

<Panel title={t('nodes.net')} text={t('nodes.net.text')}>
  <Switch
    label={t('nodes.net.open')}
    hint={t('nodes.net.open.hint')}
    disabled={form.busy}
    bind:checked={() => node.open_ports, (on) => void set(on)}
  />
  <FormError message={form.message} />
  {#if node.online && router}
    <dl>
      <dt>{t('nodes.net.local')}</dt>
      <dd>{#if node.network?.local_ip}<Copy value={node.network.local_ip} />{:else}–{/if}</dd>
      {#if node.open_ports}
        <dt>{t('nodes.net.router')}</dt>
        <dd aria-live="polite">
          {t(router.state === 'open' ? 'nodes.net.open.yes' : (`nodes.net.${router.state}` as 'nodes.net.none'))}
          {#if router.detail && ['none', 'refused'].includes(router.state)}<small>{router.detail}</small>{/if}
        </dd>
        {#if router.external_ip}
          <dt>{t('nodes.net.external')}</dt>
          <dd><Copy value={router.external_ip} /></dd>
        {/if}
      {/if}
      <dt>{t('nodes.relay')}</dt>
      <dd>
        {#if node.relay_address}
          <span class="mono">{node.relay_address}</span>
          {#if node.network?.relay}<small>{t(`nodes.relay.${node.network.relay}` as 'nodes.relay.idle')}</small>{/if}
        {:else}{t(node.local ? 'nodes.relay.none.local' : 'nodes.relay.none')}{/if}
        <div class="change"><Button size="small" onclick={() => (coding = true)}>{t(node.relay_address ? 'nodes.relay.change' : 'nodes.relay.add')}</Button></div>
      </dd>
    </dl>
  {/if}
</Panel>
{#if coding}<RelayCode {node} onclose={() => (coding = false)} />{/if}

<style>
  dl {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr);
    gap: 8px 24px;
    margin-top: 16px;
    padding-top: 16px;
    border-top: 1px solid var(--line);
  }
  dt {
    font-size: var(--t-13);
    color: var(--ink-2);
  }
  dd {
    overflow-wrap: anywhere;
  }
  .change {
    margin-top: 8px;
  }
  small {
    display: block;
    font-size: var(--t-13);
    color: var(--ink-3);
  }
</style>
