<script lang="ts">
  import { api, ApiError, type Node, type ServerDetail } from '$lib/api'
  import { Form } from '$lib/form.svelte'
  import { fmt, t } from '$lib/i18n'
  import type { OpenServer } from '$lib/live/server.svelte'
  import { freeMemory } from '$lib/server/limits'
  import PortFields from '$lib/server/PortFields.svelte'
  import StopFirst, { stopped } from '$lib/server/StopFirst.svelte'
  import Button from '$ui/Button.svelte'
  import Dialog from '$ui/Dialog.svelte'
  import Field from '$ui/Field.svelte'
  import Fold from '$ui/Fold.svelte'
  import FormError from '$ui/FormError.svelte'
  import Select from '$ui/Select.svelte'

  /** Everything to know before a server moves: where to, on which ports, and what becomes of its backups. */
  interface Props {
    server: OpenServer
    detail: ServerDetail
    onclose: () => void
  }
  let { server, detail, onclose }: Props = $props()

  const live = $derived(server.live!)
  let nodes = $state.raw<Node[] | null>(null)
  let target = $state('')
  let ports = $state.raw<Record<string, number | null>>({})
  let custom = $state(false)
  const form = new Form()
  const id = $props.id()

  async function load() {
    try {
      const all = await api.nodes.list()
      // What is installed runs on one system only.
      const here = all.find((n) => n.id === detail.node_id)?.system
      nodes = all.filter((n) => n.id !== detail.node_id && (!here || n.system === here))
      // The one with most room, as when creating a server.
      target = nodes.filter((n) => n.online).sort((a, b) => freeMemory(b) - freeMemory(a))[0]?.id ?? ''
    } catch (e) {
      form.message = e instanceof ApiError ? e.message : t('error.internal')
    }
  }
  void load()

  const node = $derived(nodes?.find((n) => n.id === target))
  const tight = $derived(!!node && freeMemory(node) < detail.limits.memory_mb)

  const submit = form.submit(async () => {
    const wished = custom ? Object.entries(ports).filter((p): p is [string, number] => p[1] !== null) : []
    await api.servers.transfer(server.id, { node_id: target, ports: wished.length ? Object.fromEntries(wished) : undefined })
    onclose()
    scrollTo({ top: 0, behavior: 'smooth' }) // where the progress is
    await server.reload()
  })
  $effect(() => {
    if (Object.keys(form.fields).some((f) => f.startsWith('ports.'))) custom = true
  })
</script>

<Dialog open title={t('transfer.title', { name: detail.name })} width={540} locked={form.busy} {onclose}>
  <form novalidate {id} onsubmit={submit}>
    <p>{t('transfer.text')}</p>
    {#if nodes && !target}
      <FormError message={t('transfer.nowhere')} />
    {:else}
      <Field
        label={t('transfer.to')}
        error={form.fields.node_id}
        hint={node && Number.isFinite(freeMemory(node)) ? t(tight ? 'transfer.tight' : 'transfer.free', { free: fmt.megabytes(freeMemory(node)), wants: fmt.megabytes(detail.limits.memory_mb) }) : undefined}
      >
        <Select
          bind:value={target}
          disabled={!nodes}
          options={(nodes ?? []).map((n) => ({ value: n.id, label: n.online ? n.name : t('transfer.away', { node: n.name }), disabled: !n.online }))}
        />
      </Field>
      <Fold title={t('transfer.ports')} text={t('transfer.ports.text')} bind:open={custom}>
        <PortFields ports={detail.template.ports} bind:values={ports} errors={form.fields} />
      </Fold>
    {/if}
    <ul>
      <li>{detail.public_address ? t('transfer.address.own', { address: detail.public_address }) : t('transfer.address')}</li>
      <li>{t('transfer.backups')}</li>
    </ul>
    <StopFirst server={live} />
    <FormError message={form.message} />
  </form>
  {#snippet actions()}
    <Button onclick={onclose} disabled={form.busy}>{t('ui.cancel')}</Button>
    <Button type="submit" form={id} variant="primary" busy={form.busy} disabled={!target || !stopped(live)}>{t('transfer.start')}</Button>
  {/snippet}
</Dialog>

<style>
  form {
    display: grid;
    gap: 18px;
  }
  p,
  ul {
    color: var(--ink-2);
  }
  ul {
    display: grid;
    gap: 6px;
    padding-left: 18px;
    list-style: disc;
  }
  li::marker {
    color: var(--ink-3);
  }
</style>
