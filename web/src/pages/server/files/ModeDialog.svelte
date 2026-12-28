<script lang="ts">
  import { Form } from '$lib/form.svelte'
  import { t } from '$lib/i18n'
  import Button from '$ui/Button.svelte'
  import Checkbox from '$ui/Checkbox.svelte'
  import Dialog from '$ui/Dialog.svelte'
  import Field from '$ui/Field.svelte'
  import FormError from '$ui/FormError.svelte'
  import TextInput from '$ui/TextInput.svelte'

  /** Unix permissions, as boxes or as the number people copy from guides. */
  let { mode, save, onclose }: { mode: string; save: (mode: string) => Promise<unknown>; onclose: () => void } = $props()

  // svelte-ignore state_referenced_locally
  let text = $state(mode.slice(-3))
  const valid = $derived(/^[0-7]{3}$/.test(text))
  const digits = $derived(valid ? [...text].map(Number) : [0, 0, 0])
  const form = new Form()
  const id = $props.id()

  const WHO = ['files.chmod.owner', 'files.chmod.group', 'files.chmod.others'] as const
  const WHAT = [
    [4, 'files.chmod.read'],
    [2, 'files.chmod.write'],
    [1, 'files.chmod.run'],
  ] as const

  const flip = (who: number, bit: number) => (text = digits.map((d, i) => (i === who ? d ^ bit : d)).join(''))
</script>

<Dialog open title={t('files.chmod')} locked={form.busy} {onclose}>
  <form {id} onsubmit={form.submit(async () => { if (valid) await save(text) })}>
    <table>
      <thead>
        <tr><td></td>{#each WHAT as [, label] (label)}<th scope="col">{t(label)}</th>{/each}</tr>
      </thead>
      <tbody>
        {#each WHO as label, who (label)}
          <tr>
            <th scope="row">{t(label)}</th>
            {#each WHAT as [bit, what] (bit)}
              <td><Checkbox bare label="{t(label)}: {t(what)}" bind:checked={() => !!(digits[who]! & bit), () => flip(who, bit)} /></td>
            {/each}
          </tr>
        {/each}
      </tbody>
    </table>
    <Field label={t('files.chmod.mode')} hint={t('files.chmod.hint')}>
      <TextInput bind:value={text} mono maxlength={3} inputmode="numeric" autocomplete="off" />
    </Field>
    <FormError message={form.message} />
  </form>
  {#snippet actions()}
    <Button onclick={onclose} disabled={form.busy}>{t('ui.cancel')}</Button>
    <Button type="submit" form={id} variant="primary" busy={form.busy} disabled={!valid}>{t('files.chmod.action')}</Button>
  {/snippet}
</Dialog>

<style>
  form {
    display: grid;
    gap: 20px;
  }
  table {
    border-collapse: collapse;
  }
  th,
  td {
    height: 42px;
    text-align: center;
    font-weight: 500;
  }
  thead th {
    height: 28px;
    font-size: var(--t-13);
    color: var(--ink-2);
  }
  tbody tr {
    border-top: 1px solid var(--line);
  }
  tbody th {
    text-align: left;
  }
  td {
    position: relative;
    width: 76px;
    line-height: 0;
  }
</style>
