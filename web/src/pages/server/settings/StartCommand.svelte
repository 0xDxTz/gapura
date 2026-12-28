<script lang="ts">
  import RotateCcw from '@lucide/svelte/icons/rotate-ccw'
  import { t } from '$lib/i18n'
  import Button from '$ui/Button.svelte'
  import Field from '$ui/Field.svelte'
  import TextArea from '$ui/TextArea.svelte'
  import { tick } from 'svelte'
  import { expand } from './changes'

  /** The command line, what may stand in it, and what becomes of it. */
  interface Props {
    value: string
    fallback: string
    /** KEY -> value, for the preview and the list of keys. */
    values: Record<string, string>
    error?: string
    disabled: boolean
  }
  let { value = $bindable(), fallback, values, error, disabled }: Props = $props()

  const shown = $derived(expand(value, values))
  let box = $state<HTMLElement>()

  /** Puts {{KEY}} where the caret stands. */
  async function insert(key: string) {
    const area = box!.querySelector('textarea')!
    const { selectionStart: from, selectionEnd: to } = area
    const text = `{{${key}}}`
    value = value.slice(0, from) + text + value.slice(to)
    await tick()
    area.focus()
    area.setSelectionRange(from + text.length, from + text.length)
  }
</script>

<div class="start" bind:this={box}>
  <Field label={t('settings.start.label')} error={error || (shown.unknown.length ? t('settings.start.unknown', { keys: shown.unknown.map((k) => `{{${k}}}`).join(', ') }) : undefined)}>
    <TextArea bind:value mono rows={3} spellcheck={false} autocapitalize="off" autocomplete="off" />
  </Field>
  {#if !disabled}
    <div class="keys" role="group" aria-label={t('settings.start.values')}>
      {#each Object.keys(values) as key (key)}
        <button type="button" class="mono" title={values[key]} aria-label={t('settings.start.insert', { key })} onclick={() => insert(key)}>{key}</button>
      {/each}
    </div>
  {/if}
  <div>
    <h3>{t('settings.start.preview')}</h3>
    <pre class="mono">{shown.text}</pre>
  </div>
  {#if !disabled && value.trim() !== fallback}
    <div><Button size="small" icon={RotateCcw} onclick={() => (value = fallback)}>{t('settings.start.reset')}</Button></div>
  {/if}
</div>

<style>
  .start {
    display: grid;
    gap: 14px;
  }
  .keys {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }
  button {
    height: 26px;
    padding: 0 8px;
    border: 1px solid var(--line);
    border-radius: var(--r-small);
    color: var(--ink-2);
    font-size: var(--t-12);
  }
  button:hover {
    border-color: var(--edge);
    color: var(--ink);
  }
  h3 {
    font-size: var(--t-13);
    font-weight: 600;
  }
  pre {
    margin-top: 4px;
    font-size: var(--t-13);
    color: var(--ink-2);
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }
  @media (pointer: coarse) {
    button {
      height: 36px;
      padding: 0 11px;
    }
  }
</style>
