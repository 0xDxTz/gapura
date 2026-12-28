<script lang="ts">
  import TriangleAlert from '@lucide/svelte/icons/triangle-alert'
  import type { NodeInfo } from '$lib/api'
  import { t } from '$lib/i18n'
  import Copy from '$ui/Copy.svelte'
  import Notice from '$ui/Notice.svelte'
  import { readWarning } from './isolation'

  let { info }: { info: NodeInfo } = $props()
</script>

{#if info.warnings.length}
  <Notice icon={TriangleAlert} tone="warn" title={t('nodes.warnings')}>
    <ul>
      {#each info.warnings.map(readWarning) as { text, command, then } (text)}
        <li>
          <p>{text}</p>
          {#if command}
            <Copy value={command} block />
            {#if then}<p>{t('nodes.warnings.then')}</p>{/if}
          {/if}
        </li>
      {/each}
    </ul>
  </Notice>
{/if}

<style>
  ul,
  li {
    display: grid;
    gap: 8px;
  }
  ul {
    gap: 18px;
    margin-top: 6px;
  }
</style>
