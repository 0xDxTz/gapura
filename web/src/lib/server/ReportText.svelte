<script lang="ts">
  import { t } from '$lib/i18n'

  /** Shown exactly as it is, because people decide by it whether to post it. */
  let { text }: { text: string } = $props()
</script>

<!-- svelte-ignore a11y_no_noninteractive_tabindex (the dialog scrolls, and the keyboard has to get to the end of the text) -->
<pre tabindex="0" role="region" aria-label={t('report.what')}>{text}</pre>

<style>
  pre {
    padding: 12px 14px;
    border: 1px solid var(--line);
    border-radius: var(--r-control);
    background: var(--raised);
    font-family: var(--mono);
    font-size: var(--t-12);
    line-height: 1.6;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }
</style>
