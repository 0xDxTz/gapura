<script lang="ts">
  import { api, type Node, type NodeJoin } from '$lib/api'
  import { Form } from '$lib/form.svelte'
  import { fmt, t } from '$lib/i18n'
  import { toasts } from '$lib/toasts.svelte'
  import Button from '$ui/Button.svelte'
  import Dialog from '$ui/Dialog.svelte'
  import Field from '$ui/Field.svelte'
  import Fold from '$ui/Fold.svelte'
  import FormError from '$ui/FormError.svelte'
  import NumberInput from '$ui/NumberInput.svelte'
  import TextInput from '$ui/TextInput.svelte'
  import { untrack } from 'svelte'
  import Join from './Join.svelte'
  import { nodes } from './live.svelte'

  /** Adds a node, up to the moment it connects, or changes one. Mounted while it is open. */
  interface Props {
    /** The node to change. Without it a new one is made. */
    node?: Node
    onclose: () => void
  }
  let { node, onclose }: Props = $props()
  const id = $props.id()

  const start = untrack(() => node)
  let name = $state(start?.name ?? '')
  let host = $state(start?.public_host ?? '')
  // The panel's own default range, spelled out so that it can be seen and changed.
  let first = $state<number | null>(start?.port_start ?? 25565)
  let last = $state<number | null>(start?.port_end ?? 28564)
  const inGB = (mb = 0) => (mb ? Math.round((mb / 1024) * 100) / 100 : null)
  let memory = $state<number | null>(inGB(start?.memory_mb))
  let disk = $state<number | null>(inGB(start?.disk_mb))
  let more = $state(false)
  let made = $state.raw<NodeJoin | null>(null)

  const form = new Form()
  const save = form.submit(async () => {
    const values = {
      name,
      public_host: host,
      port_start: first ?? 0,
      port_end: last ?? 0,
      memory_mb: Math.round((memory ?? 0) * 1024),
      disk_mb: Math.round((disk ?? 0) * 1024),
    }
    if (node) await api.nodes.update(node.id, values)
    else made = await api.nodes.create(values)
    void nodes.load()
    if (!node) return
    toasts.ok(t('nodes.saved'))
    onclose()
  })
  $effect(() => {
    if (Object.keys(form.fields).some((f) => /port|_mb/.test(f))) more = true
  })
</script>

{#snippet limits()}
  <div class="pair">
    <Field label={t('nodes.port_start')} error={form.fields.port_start}><NumberInput bind:value={first} min={1} max={65535} /></Field>
    <Field label={t('nodes.port_end')} error={form.fields.port_end}><NumberInput bind:value={last} min={1} max={65535} /></Field>
    <Field
      label={t('nodes.memory')}
      hint={node?.info ? t('nodes.has', { size: fmt.megabytes(node.info.memory_mb) }) : undefined}
      error={form.fields.memory_mb}
    >
      <NumberInput bind:value={memory} unit="GB" min={0} step="any" placeholder={t('nodes.everything')} />
    </Field>
    <Field
      label={t('nodes.disk')}
      hint={node?.info ? t('nodes.has', { size: fmt.megabytes(node.info.disk_mb) }) : undefined}
      error={form.fields.disk_mb}
    >
      <NumberInput bind:value={disk} unit="GB" min={0} step="any" placeholder={t('nodes.everything')} />
    </Field>
  </div>
{/snippet}

<Dialog
  open
  title={made ? t('nodes.join.title', { name: made.node.name }) : node ? t('nodes.edit.title', { name: node.name }) : t('nodes.add')}
  width={made ? 620 : 520}
  locked={form.busy}
  {onclose}
>
  {#if made}
    <Join join={made} />
  {:else}
    <form novalidate {id} class="stack" onsubmit={save}>
      <Field label={t('nodes.name')} hint={node ? undefined : t('nodes.name.hint')} error={form.fields.name}>
        <TextInput bind:value={name} autofocus autocomplete="off" spellcheck={false} />
      </Field>
      <Field label={t('nodes.host')} hint={t('nodes.host.hint')} error={form.fields.public_host}>
        <TextInput bind:value={host} mono autocomplete="off" autocapitalize="off" spellcheck={false} placeholder="play.example.com" />
      </Field>
      {#if node}{@render limits()}{:else}
        <Fold title={t('nodes.more')} text={t('nodes.more.text')} bind:open={more}>{@render limits()}</Fold>
      {/if}
      <FormError message={form.message} />
    </form>
  {/if}
  {#snippet actions()}
    {#if made}
      <Button onclick={onclose}>{t('ui.close')}</Button>
    {:else}
      <Button onclick={onclose} disabled={form.busy}>{t('ui.cancel')}</Button>
      <Button type="submit" form={id} variant="primary" busy={form.busy}>{t(node ? 'account.save' : 'nodes.add.next')}</Button>
    {/if}
  {/snippet}
</Dialog>

<style>
  .stack {
    display: grid;
    gap: 18px;
  }
  .pair {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 16px;
  }
</style>
