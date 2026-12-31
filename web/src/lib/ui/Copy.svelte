<script lang="ts">
  import Check from '@lucide/svelte/icons/check'
  import CopyIcon from '@lucide/svelte/icons/copy'
  import { copy } from '$lib/clipboard'
  import { t } from '$lib/i18n'

  interface Props {
    /** What lands on the clipboard. */
    value: string
    /** What is shown, when different. */
    text?: string
    /** Commands and secrets: a full-width block that wraps instead of clipping. */
    block?: boolean
    /** What it is, for people who cannot see the label beside it. */
    name?: string
  }
  let { value, text = value, block = false, name }: Props = $props()

  // In a narrow place an address loses the end of its host, never its port.
  const tail = $derived(block ? '' : (/:\d+$/.exec(text)?.[0] ?? ''))
  const head = $derived(text.slice(0, text.length - tail.length))

  let copied = $state(false)
  let timer: ReturnType<typeof setTimeout>
  async function run() {
    copied = await copy(value)
    clearTimeout(timer)
    timer = setTimeout(() => (copied = false), 1600)
  }
</script>

<button type="button" class={{ block, copied }} onclick={run} title={t('ui.copy')} aria-label={name ? `${t('ui.copy')}: ${name}, ${text}` : undefined}>
  <span class="mono">{head}</span>{#if tail}<span class="mono tail">{tail}</span>{/if}
  {#if copied}<Check size={14} strokeWidth={2.4} />{:else}<CopyIcon size={14} />{/if}
  <span class="sr" aria-live="polite">{copied ? t('ui.copied') : ''}</span>
</button>

<style>
  button {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    max-width: 100%;
    color: var(--ink-2);
    border-radius: 4px;
    text-align: left;
  }
  .mono {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .tail {
    flex: none;
    margin-left: -6px;
  }
  button :global(svg) {
    color: var(--ink-3);
    opacity: 0;
    transition: opacity var(--quick);
  }
  button:is(:hover, :focus-visible, .copied, .block) :global(svg) {
    opacity: 1;
  }
  button:hover {
    color: var(--ink);
  }
  .copied :global(svg) {
    color: var(--ok) !important;
  }
  .block {
    width: 100%;
    justify-content: space-between;
    gap: 12px;
    padding: 10px 12px;
    border: 1px solid var(--line);
    border-radius: var(--r-control);
    background: var(--raised);
    color: var(--ink);
  }
  .block .mono {
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }
  @media (hover: none) {
    button :global(svg) {
      opacity: 1;
    }
    button:not(.block) {
      min-height: 28px;
    }
  }
</style>
