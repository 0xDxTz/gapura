<script lang="ts">
  import { confirmer } from '$lib/confirm.svelte'
  import { Form } from '$lib/form.svelte'
  import { t } from '$lib/i18n'
  import Button from './Button.svelte'
  import Dialog from './Dialog.svelte'
  import Field from './Field.svelte'
  import FormError from './FormError.svelte'
  import TextInput from './TextInput.svelte'

  // Mounted once by App; open it with confirm() from $lib/confirm.svelte.
  const question = $derived(confirmer.question)
  let typed = $state('')
  const form = new Form()
  const id = $props.id()

  $effect(() => {
    void question
    typed = ''
    form.reset()
  })

  const submit = form.submit(async () => {
    if (question?.type && typed.trim() !== question.type) return
    await question?.run?.()
    confirmer.settle(true)
  })
</script>

{#if question}
  <Dialog open title={question.title} locked={form.busy} onclose={() => confirmer.settle(false)}>
    <form {id} onsubmit={submit}>
      <p>{question.body}</p>
      {#if question.type}
        <Field label={t('ui.confirm.type', { text: question.type })}>
          <TextInput bind:value={typed} autofocus autocomplete="off" autocapitalize="off" spellcheck={false} />
        </Field>
      {/if}
      <FormError message={form.message} />
    </form>
    {#snippet actions()}
      <Button onclick={() => confirmer.settle(false)} disabled={form.busy} autofocus={question.danger && !question.type}>{question.dismiss ?? t('ui.cancel')}</Button>
      <Button
        type="submit"
        form={id}
        variant={question.danger ? 'danger-fill' : 'primary'}
        busy={form.busy}
        autofocus={!question.type && !question.danger}
        disabled={!!question.type && typed.trim() !== question.type}
      >
        {question.action}
      </Button>
    {/snippet}
  </Dialog>
{/if}

<style>
  form {
    display: grid;
    gap: 16px;
  }
  p {
    color: var(--ink-2);
  }
</style>
