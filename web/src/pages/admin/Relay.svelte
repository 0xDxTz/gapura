<script lang="ts">
  import { api, ApiError, type Relay } from '$lib/api'
  import { Form } from '$lib/form.svelte'
  import { t } from '$lib/i18n'
  import { toasts } from '$lib/toasts.svelte'
  import Button from '$ui/Button.svelte'
  import Checkbox from '$ui/Checkbox.svelte'
  import ErrorState from '$ui/ErrorState.svelte'
  import Field from '$ui/Field.svelte'
  import FormError from '$ui/FormError.svelte'
  import NumberInput from '$ui/NumberInput.svelte'
  import Panel from '$ui/Panel.svelte'
  import Skeleton from '$ui/Skeleton.svelte'
  import TextInput from '$ui/TextInput.svelte'
  import Head from './settings/Head.svelte'

  /** The panel as a way in for nodes that players cannot reach. */
  let ready = $state(false)
  let error = $state('')
  let enabled = $state(false)
  let host = $state('')
  let first = $state<number | null>(null)
  let last = $state<number | null>(null)
  let mbit = $state<number | null>(null)

  function show(relay: Relay) {
    ;({ enabled, host, port_start: first, port_end: last } = relay)
    mbit = relay.mbit || null
    ready = true
  }
  async function load() {
    try {
      show(await api.relay.get())
      error = ''
    } catch (e) {
      error = e instanceof ApiError ? e.message : t('error.internal')
    }
  }
  void load()

  const form = new Form()
  const save = form.submit(async () => {
    show(await api.relay.save({ enabled, host, port_start: first ?? 0, port_end: last ?? 0, mbit: mbit ?? 0 }))
    toasts.ok(t(enabled ? 'relay.saved.on' : 'relay.saved.off'))
  })
</script>

<Head />

{#if !ready}
  {#if error}<ErrorState message={error} retry={load} />{:else}<Skeleton height={420} />{/if}
{:else}
  <div class="split">
    <form novalidate onsubmit={save}>
      <Panel title={t('relay.title')} text={t('relay.text')}>
        <div class="stack">
          <Checkbox bind:checked={enabled} label={t('relay.enabled')} hint={t('relay.enabled.hint')} />
          <Field label={t('relay.host')} hint={t('relay.host.hint')} error={form.fields.host}>
            <TextInput bind:value={host} mono autocomplete="off" autocapitalize="off" spellcheck={false} placeholder="play.example.com" />
          </Field>
          <div class="pair">
            <Field label={t('nodes.port_start')} error={form.fields.port_start}><NumberInput bind:value={first} min={1024} max={65535} /></Field>
            <Field label={t('nodes.port_end')} error={form.fields.port_end}><NumberInput bind:value={last} min={1024} max={65535} /></Field>
            <Field label={t('relay.mbit')} hint={t('relay.mbit.hint')} error={form.fields.mbit}>
              <NumberInput bind:value={mbit} unit="Mbit/s" min={0} placeholder={t('relay.mbit.none')} />
            </Field>
          </div>
          <FormError message={form.message} />
        </div>
        {#snippet footer()}
          <Button type="submit" variant="primary" busy={form.busy}>{t('account.save')}</Button>
        {/snippet}
      </Panel>
    </form>
    <div class="side">
      <h2>{t('relay.how')}</h2>
      <ol>
        <li>{t('relay.how.firewall', { ports: `${first ?? ''}–${last ?? ''}` })}</li>
        <li>{t('relay.how.server')}</li>
      </ol>
      <h2>{t('relay.cost')}</h2>
      <p>{t('relay.cost.traffic')}</p>
      <p>{t('relay.cost.udp')}</p>
      <p>{t('relay.cost.address')}</p>
      <h2>{t('relay.own')}</h2>
      <p>{t('relay.own.text')}</p>
    </div>
  </div>
{/if}

<style>
  .split {
    display: grid;
    grid-template-columns: minmax(0, 1fr) 300px;
    align-items: start;
    gap: 48px;
  }
  .stack {
    display: grid;
    gap: 20px;
  }
  .pair {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(150px, 100%), 1fr));
    gap: 18px 20px;
  }
  .side {
    display: grid;
    gap: 10px;
    font-size: var(--t-13);
    color: var(--ink-2);
  }
  h2 {
    font-size: var(--t-14);
    font-weight: 650;
    color: var(--ink);
  }
  h2:not(:first-child) {
    margin-top: 12px;
  }
  ol {
    display: grid;
    gap: 8px;
    padding-left: 18px;
    list-style: decimal;
  }
  @media (max-width: 999px) {
    .split {
      grid-template-columns: minmax(0, 1fr);
      gap: 28px;
    }
  }
</style>
