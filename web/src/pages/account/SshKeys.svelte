<script lang="ts">
  import FileKey from '@lucide/svelte/icons/file-key-2'
  import Plus from '@lucide/svelte/icons/plus'
  import Trash from '@lucide/svelte/icons/trash-2'
  import { api, ApiError, type SSHKey } from '$lib/api'
  import { confirm } from '$lib/confirm.svelte'
  import { Form } from '$lib/form.svelte'
  import { t } from '$lib/i18n'
  import { toasts } from '$lib/toasts.svelte'
  import Button from '$ui/Button.svelte'
  import Copy from '$ui/Copy.svelte'
  import Dialog from '$ui/Dialog.svelte'
  import EmptyState from '$ui/EmptyState.svelte'
  import ErrorState from '$ui/ErrorState.svelte'
  import Field from '$ui/Field.svelte'
  import FormError from '$ui/FormError.svelte'
  import IconButton from '$ui/IconButton.svelte'
  import Skeleton from '$ui/Skeleton.svelte'
  import Table from '$ui/Table.svelte'
  import TextArea from '$ui/TextArea.svelte'
  import TextInput from '$ui/TextInput.svelte'
  import Time from '$ui/Time.svelte'

  /** Keys that open SFTP without a password. */
  const id = $props.id()
  let keys = $state.raw<SSHKey[] | null>(null)
  let error = $state('')
  let open = $state(false)
  let name = $state('')
  let publicKey = $state('')

  async function load() {
    try {
      keys = await api.account.sshKeys()
      error = ''
    } catch (e) {
      error = e instanceof ApiError ? e.message : t('error.internal')
    }
  }
  void load()

  function begin() {
    name = publicKey = ''
    form.reset()
    open = true
  }
  const form = new Form()
  const add = form.submit(async () => {
    const made = await api.account.addSshKey({ name, public_key: publicKey })
    keys = [made, ...(keys ?? [])]
    open = false
    toasts.ok(t('account.ssh.added'))
  })

  const remove = (key: SSHKey) =>
    confirm({
      title: t('account.ssh.remove.title', { name: key.name }),
      body: t('account.ssh.remove.text'),
      action: t('account.ssh.remove'),
      danger: true,
      run: async () => {
        await api.account.removeSshKey(key.id)
        keys = keys?.filter((k) => k.id !== key.id) ?? null
        toasts.ok(t('account.ssh.removed'))
      },
    })
</script>

<section>
  <header>
    <div>
      <h2>{t('account.ssh')}</h2>
      <p>{t('account.ssh.text')}</p>
    </div>
    {#if keys?.length}<Button icon={Plus} onclick={begin}>{t('account.ssh.add')}</Button>{/if}
  </header>

  {#if !keys}
    {#if error}<ErrorState message={error} retry={load} />{:else}<Skeleton height={56} count={2} gap={1} />{/if}
  {:else if !keys.length}
    <EmptyState icon={FileKey} text={t('account.ssh.empty')}>
      <Button icon={Plus} onclick={begin}>{t('account.ssh.add')}</Button>
    </EmptyState>
  {:else}
    <Table
      label={t('account.ssh')}
      columns={[
        { key: 'name', label: t('account.key.name') },
        { key: 'fingerprint', label: t('account.ssh.fingerprint') },
        { key: 'used', label: t('account.key.used') },
      ]}
      rows={keys}
      rowKey={(k) => k.id}
    >
      {#snippet cell(key, column)}
        {#if column === 'name'}{key.name}
        {:else if column === 'fingerprint'}
          <span class="print"><span class="mono">{key.fingerprint}</span><small>{key.type.replace(/^ssh-/, '')}</small></span>
        {:else if key.last_used_at}<Time at={key.last_used_at} />{:else}{t('account.key.never_used')}{/if}
      {/snippet}
      {#snippet actions(key)}
        <IconButton icon={Trash} label={t('account.key.delete.name', { name: key.name })} onclick={() => remove(key)} />
      {/snippet}
    </Table>
  {/if}
</section>

<Dialog bind:open title={t('account.ssh.add')} width={560} locked={form.busy}>
  <form novalidate {id} class="stack" onsubmit={add}>
    <Field label={t('account.ssh.public')} hint={t('account.ssh.public.hint')} error={form.fields.public_key}>
      <TextArea bind:value={publicKey} mono rows={4} autofocus spellcheck={false} autocomplete="off" placeholder="ssh-ed25519 AAAAC3Nza…" />
    </Field>
    <Field label={t('account.key.name')} note={t('account.ssh.name.note')} error={form.fields.name}>
      <TextInput bind:value={name} autocomplete="off" />
    </Field>
    <FormError message={form.message} />
    <div class="make">
      <p>{t('account.ssh.make')}</p>
      <Copy value="ssh-keygen -t ed25519" block />
    </div>
  </form>
  {#snippet actions()}
    <Button onclick={() => (open = false)} disabled={form.busy}>{t('ui.cancel')}</Button>
    <Button type="submit" form={id} variant="primary" busy={form.busy} disabled={!publicKey.trim()}>{t('account.ssh.add')}</Button>
  {/snippet}
</Dialog>

<style>
  header {
    display: flex;
    flex-wrap: wrap;
    align-items: end;
    justify-content: space-between;
    gap: 12px 32px;
    margin-bottom: 14px;
  }
  header div {
    flex: 1 1 300px;
  }
  h2 {
    font-size: var(--t-16);
    font-weight: 650;
  }
  p {
    max-width: 70ch;
    color: var(--ink-2);
  }
  .print {
    display: inline-grid;
    min-width: 0;
    line-height: 1.4;
  }
  .print .mono {
    overflow-wrap: anywhere;
  }
  small {
    font-size: var(--t-13);
    color: var(--ink-3);
  }
  .stack {
    display: grid;
    gap: 18px;
  }
  .make {
    display: grid;
    gap: 8px;
    padding-top: 16px;
    border-top: 1px solid var(--line);
  }
  .make p {
    font-size: var(--t-13);
  }
</style>
