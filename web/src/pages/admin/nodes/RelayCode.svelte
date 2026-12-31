<script lang="ts">
  import { api, type Node } from '$lib/api'
  import { Form } from '$lib/form.svelte'
  import { t } from '$lib/i18n'
  import { toasts } from '$lib/toasts.svelte'
  import Button from '$ui/Button.svelte'
  import Dialog from '$ui/Dialog.svelte'
  import Field from '$ui/Field.svelte'
  import FormError from '$ui/FormError.svelte'
  import PasswordInput from '$ui/PasswordInput.svelte'
  import { nodes } from './live.svelte'

  /** Gives a node a relay of its own (`gapura relay`), or takes it away. */
  let { node, onclose }: { node: Node; onclose: () => void } = $props()
  const id = $props.id()

  let code = $state('')
  const form = new Form()
  const save = (value: string) =>
    form.submit(async () => {
      await api.nodes.update(node.id, { relay_code: value })
      void nodes.load()
      toasts.ok(t(value ? 'nodes.relay.saved' : 'nodes.relay.removed'))
      onclose()
    })
</script>

<Dialog open title={t('nodes.relay.title')} width={520} locked={form.busy} {onclose}>
  <form novalidate {id} class="stack" onsubmit={(e) => save(code.trim())(e)}>
    <p>{t('nodes.relay.text')}</p>
    <pre class="mono">gapura relay
gapura relay add {node.name.replace(/[^\w.-]+/g, '-')}</pre>
    <Field label={t('nodes.relay.code')} hint={t('nodes.relay.code.hint')} error={form.fields.relay_code}>
      <PasswordInput bind:value={code} autocomplete="off" placeholder="gpr_…@relay.example.com:8421" />
    </Field>
    <FormError message={form.message} />
  </form>
  {#snippet actions()}
    {#if node.relay_address}<Button variant="danger" disabled={form.busy} onclick={save('')}>{t('nodes.relay.remove')}</Button>{/if}
    <Button type="submit" form={id} variant="primary" busy={form.busy} disabled={!code.trim()}>{t('account.save')}</Button>
  {/snippet}
</Dialog>

<style>
  .stack {
    display: grid;
    gap: 16px;
  }
  p {
    color: var(--ink-2);
  }
  pre {
    padding: 10px 12px;
    border-radius: var(--r-control);
    background: var(--raised);
    white-space: pre-wrap;
  }
</style>
