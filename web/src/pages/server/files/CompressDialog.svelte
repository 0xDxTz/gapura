<script lang="ts">
  import { t } from '$lib/i18n'
  import Button from '$ui/Button.svelte'
  import Dialog from '$ui/Dialog.svelte'
  import Field from '$ui/Field.svelte'
  import Segmented from '$ui/Segmented.svelte'
  import TextInput from '$ui/TextInput.svelte'
  import { validName } from './paths'

  /** Asks for the name and format of an archive. */
  interface Props {
    n: number
    /** Suggested name without extension. */
    name: string
    taken: ReadonlySet<string>
    onpick: (name: string) => void
    onclose: () => void
  }
  let { n, name, taken, onpick, onclose }: Props = $props()

  // svelte-ignore state_referenced_locally
  let stem = $state(name)
  let format = $state<'.zip' | '.tar.gz'>('.zip')
  const id = $props.id()

  const full = $derived(stem.trim() + format)
  const problem = $derived(!validName(stem.trim()) ? t('files.name.bad') : taken.has(full) ? t('files.exists', { n: 1 }) : '')

  function submit(e: SubmitEvent) {
    e.preventDefault()
    if (!problem) onpick(full)
  }
</script>

<Dialog open title={t('files.compress.title', { n })} {onclose}>
  <form {id} onsubmit={submit}>
    <Field label={t('files.compress.name')} error={problem}>
      <TextInput bind:value={stem} autofocus autocomplete="off" spellcheck={false} />
    </Field>
    <Segmented
      label={t('files.compress.format')}
      bind:value={format}
      options={[
        { value: '.zip', label: '.zip' },
        { value: '.tar.gz', label: '.tar.gz' },
      ]}
    />
  </form>
  {#snippet actions()}
    <Button onclick={onclose}>{t('ui.cancel')}</Button>
    <Button type="submit" form={id} variant="primary" disabled={!!problem}>{t('files.compress')}</Button>
  {/snippet}
</Dialog>

<style>
  form {
    display: grid;
    gap: 16px;
  }
</style>
