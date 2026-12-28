<script lang="ts">
  import KeyRound from '@lucide/svelte/icons/key-round'
  import Plus from '@lucide/svelte/icons/plus'
  import Trash from '@lucide/svelte/icons/trash-2'
  import { api, ApiError, type APIKey, type CreatedAPIKey } from '$lib/api'
  import { confirm } from '$lib/confirm.svelte'
  import { Form } from '$lib/form.svelte'
  import { fmt, t } from '$lib/i18n'
  import { now } from '$lib/live/now.svelte'
  import { toasts } from '$lib/toasts.svelte'
  import Button from '$ui/Button.svelte'
  import Copy from '$ui/Copy.svelte'
  import Dialog from '$ui/Dialog.svelte'
  import EmptyState from '$ui/EmptyState.svelte'
  import ErrorState from '$ui/ErrorState.svelte'
  import Field from '$ui/Field.svelte'
  import FormError from '$ui/FormError.svelte'
  import IconButton from '$ui/IconButton.svelte'
  import Select from '$ui/Select.svelte'
  import Skeleton from '$ui/Skeleton.svelte'
  import Table from '$ui/Table.svelte'
  import TextInput from '$ui/TextInput.svelte'
  import Time from '$ui/Time.svelte'
  import Head from './Head.svelte'
  import SshKeys from './SshKeys.svelte'

  const id = $props.id()
  let keys = $state.raw<APIKey[] | null>(null)
  let error = $state('')
  let open = $state(false)
  let name = $state('')
  let days = $state('90')
  let made = $state.raw<CreatedAPIKey | null>(null)

  async function load() {
    try {
      keys = await api.account.keys()
      error = ''
    } catch (e) {
      error = e instanceof ApiError ? e.message : t('error.internal')
    }
  }
  void load()

  const form = new Form()
  const create = form.submit(async () => {
    made = await api.account.createKey({ name, expires_in_days: Number(days) || undefined })
    void load()
  })
  function begin() {
    made = null
    name = ''
    form.reset()
    open = true
  }

  const example = $derived(made ? `curl -H "Authorization: Bearer ${made.key}" ${location.origin}/api/servers` : '')

  const remove = (key: APIKey) =>
    confirm({
      title: t('account.key.delete.title', { name: key.name }),
      body: t('account.key.delete.text'),
      action: t('account.key.delete'),
      danger: true,
      run: async () => {
        await api.account.deleteKey(key.id)
        keys = keys?.filter((k) => k.id !== key.id) ?? null
        toasts.ok(t('account.key.deleted'))
      },
    })
  const expired = (key: APIKey) => !!key.expires_at && Date.parse(key.expires_at) < now.at
</script>

<Head />

<div class="intro">
  <div>
    <h2>{t('account.keys')}</h2>
    <p>{t('account.keys.text')}</p>
  </div>
  {#if keys?.length}<Button variant="primary" icon={Plus} onclick={begin}>{t('account.key.create')}</Button>{/if}
</div>

{#if !keys}
  {#if error}<ErrorState message={error} retry={load} />{:else}<Skeleton height={56} count={3} gap={1} />{/if}
{:else if !keys.length}
  <EmptyState icon={KeyRound} text={t('account.keys.empty')}>
    <Button variant="primary" icon={Plus} onclick={begin}>{t('account.key.create')}</Button>
  </EmptyState>
{:else}
  <Table
    label={t('account.keys')}
    columns={[
      { key: 'name', label: t('account.key.name') },
      { key: 'prefix', label: t('account.key.prefix') },
      { key: 'used', label: t('account.key.used') },
      { key: 'expires', label: t('account.key.expires') },
    ]}
    rows={keys}
    rowKey={(k) => k.id}
  >
    {#snippet cell(key, column)}
      {#if column === 'name'}{key.name}
      {:else if column === 'prefix'}<span class="mono">{key.prefix}…</span>
      {:else if column === 'used'}{#if key.last_used_at}<Time at={key.last_used_at} />{:else}{t('account.key.never_used')}{/if}
      {:else if !key.expires_at}{t('account.key.never')}
      {:else if expired(key)}<span class="expired">{t('account.key.expired', { date: fmt.date(key.expires_at) })}</span>
      {:else}{fmt.date(key.expires_at)}{/if}
    {/snippet}
    {#snippet actions(key)}
      <IconButton icon={Trash} label={t('account.key.delete.name', { name: key.name })} onclick={() => remove(key)} />
    {/snippet}
  </Table>
{/if}

<div class="ssh"><SshKeys /></div>

<Dialog bind:open title={made ? t('account.key.made', { name: made.name }) : t('account.key.create')} width={made ? 560 : 460} locked={form.busy}>
  {#if made}
    <div class="stack">
      <p>{t('account.key.once')}</p>
      <Copy value={made.key} block />
      <div class="stack tight">
        <b>{t('account.key.try')}</b>
        <Copy value={example} block />
      </div>
      <p>{t('account.key.sftp')}</p>
    </div>
  {:else}
    <form novalidate {id} class="stack" onsubmit={create}>
      <Field label={t('account.key.name')} hint={t('account.key.name.hint')} error={form.fields.name}>
        <TextInput bind:value={name} autofocus autocomplete="off" />
      </Field>
      <Field label={t('account.key.expires')} error={form.fields.expires_in_days}>
        <Select
          bind:value={days}
          options={[
            { value: '30', label: t('account.key.days', { n: 30 }) },
            { value: '90', label: t('account.key.days', { n: 90 }) },
            { value: '365', label: t('account.key.year') },
            { value: '0', label: t('account.key.never') },
          ]}
        />
      </Field>
      <FormError message={form.message} />
    </form>
  {/if}
  {#snippet actions()}
    {#if made}
      <Button variant="primary" onclick={() => (open = false)}>{t('ui.done')}</Button>
    {:else}
      <Button onclick={() => (open = false)} disabled={form.busy}>{t('ui.cancel')}</Button>
      <Button type="submit" form={id} variant="primary" busy={form.busy}>{t('account.key.create')}</Button>
    {/if}
  {/snippet}
</Dialog>

<style>
  .intro {
    display: flex;
    flex-wrap: wrap;
    align-items: end;
    justify-content: space-between;
    gap: 12px 32px;
    margin-bottom: 14px;
  }
  p {
    max-width: 70ch;
    color: var(--ink-2);
  }
  .intro div {
    flex: 1 1 300px;
  }
  h2 {
    font-size: var(--t-16);
    font-weight: 650;
  }
  .ssh {
    margin-top: 40px;
  }
  .expired {
    color: var(--bad);
  }
  .stack {
    display: grid;
    gap: 16px;
  }
  .tight {
    gap: 6px;
  }
  b {
    font-weight: 600;
    font-size: var(--t-13);
  }
</style>
