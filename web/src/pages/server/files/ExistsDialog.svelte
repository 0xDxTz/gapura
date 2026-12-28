<script lang="ts">
  import { t } from '$lib/i18n'
  import Button from '$ui/Button.svelte'
  import Dialog from '$ui/Dialog.svelte'

  /** Asked once for a whole upload, not once per file. */
  let { paths, answer }: { paths: readonly string[]; answer: (what: 'overwrite' | 'skip' | null) => void } = $props()
  const SHOWN = 6
</script>

<Dialog open title={t('files.exists', { n: paths.length })} onclose={() => answer(null)}>
  <ul class="mono">
    {#each paths.slice(0, SHOWN) as path (path)}<li>{path}</li>{/each}
  </ul>
  {#if paths.length > SHOWN}<p>{t('files.exists.more', { n: paths.length - SHOWN })}</p>{/if}
  <p>{t('files.exists.body')}</p>
  {#snippet actions()}
    <Button onclick={() => answer(null)}>{t('ui.cancel')}</Button>
    <Button onclick={() => answer('skip')} autofocus>{t('files.exists.skip')}</Button>
    <Button variant="danger-fill" onclick={() => answer('overwrite')}>{t('files.exists.overwrite')}</Button>
  {/snippet}
</Dialog>

<style>
  li {
    padding: 3px 0;
    overflow-wrap: anywhere;
  }
  p {
    margin-top: 10px;
    color: var(--ink-2);
  }
</style>
