<script lang="ts">
  import Check from '@lucide/svelte/icons/check'
  import CopyIcon from '@lucide/svelte/icons/copy'
  import { copy } from '$lib/clipboard'
  import { t } from '$lib/i18n'
  import { toasts } from '$lib/toasts.svelte'
  import IconButton from '$ui/IconButton.svelte'

  /** A longer piece of code to read or copy. */
  let { text }: { text: string } = $props()
  let copied = $state(false)
  async function run() {
    copied = await copy(text)
    if (!copied) toasts.error(t('ui.copy.failed'))
    setTimeout(() => (copied = false), 1600)
  }
</script>

<div>
  <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
  <pre tabindex="0">{text}</pre>
  <span><IconButton icon={copied ? Check : CopyIcon} tone={copied ? 'ok' : undefined} label={t(copied ? 'ui.copied' : 'ui.copy')} onclick={run} /></span>
</div>

<style>
  div {
    position: relative;
  }
  pre {
    max-height: 420px;
    padding: 14px 52px 14px 16px;
    overflow: auto;
    border: 1px solid var(--line);
    border-radius: var(--r-control);
    background: var(--raised);
    font: 400 var(--t-13) / 1.55 var(--mono);
    font-feature-settings: 'calt' 0;
    tab-size: 2;
  }
  span {
    position: absolute;
    top: 6px;
    right: 8px;
    border-radius: var(--r-control);
    background: var(--raised);
  }
</style>
