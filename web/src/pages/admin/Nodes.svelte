<script lang="ts">
  import HardDrive from '@lucide/svelte/icons/hard-drive'
  import Plus from '@lucide/svelte/icons/plus'
  import { t } from '$lib/i18n'
  import { router } from '$lib/router/router.svelte'
  import Button from '$ui/Button.svelte'
  import EmptyState from '$ui/EmptyState.svelte'
  import ErrorState from '$ui/ErrorState.svelte'
  import PageHeader from '$ui/PageHeader.svelte'
  import Rows from '$ui/Rows.svelte'
  import Skeleton from '$ui/Skeleton.svelte'
  import { nodes } from './nodes/live.svelte'
  import NodeForm from './nodes/NodeForm.svelte'
  import NodeRow from './nodes/NodeRow.svelte'
  import './nodes/cols.css'

  $effect(() => nodes.watch())
  // In the address, so that "add a node" can be linked to.
  const adding = $derived(router.query.has('add'))
  const add = () => router.setQuery({ add: '1' })
</script>

<svelte:head><title>{t('nav.nodes')}</title></svelte:head>

<PageHeader title={t('nav.nodes')} text={t('nodes.text')}>
  {#snippet actions()}
    {#if nodes.list?.length}<Button variant="primary" icon={Plus} onclick={add}>{t('nodes.add')}</Button>{/if}
  {/snippet}
</PageHeader>

{#if !nodes.list}
  {#if nodes.error}
    <ErrorState message={nodes.error.message} retry={() => nodes.load()} />
  {:else}
    <Skeleton height={84} count={3} gap={1} />
  {/if}
{:else if !nodes.list.length}
  <EmptyState icon={HardDrive} text={t('nodes.empty')}>
    <Button variant="primary" icon={Plus} onclick={add}>{t('nodes.add')}</Button>
  </EmptyState>
{:else}
  <div class="node-cols head">
    <span></span><span></span>
    <span>{t('stat.cpu')}</span>
    <span>{t('stat.memory')}</span>
    <span>{t('stat.disk')}</span>
    <span class="end">{t('home.title')}</span>
  </div>
  <Rows label={t('nav.nodes')} rows={nodes.list} rowKey={(n) => n.info.id}>
    {#snippet row(node)}<NodeRow {node} />{/snippet}
  </Rows>
  <p class="legend"><i class="used"></i>{t('nodes.used')}<i class="reserved"></i>{t('nodes.reserved')}</p>
{/if}

{#if adding}<NodeForm onclose={() => router.setQuery({ add: undefined })} />{/if}

<style>
  .head {
    padding: 0 20px 8px;
    font-size: var(--t-13);
    color: var(--ink-3);
  }
  .end {
    text-align: right;
  }
  .legend {
    display: flex;
    align-items: center;
    gap: 7px;
    margin: 12px 0 0 2px;
    font-size: var(--t-13);
    color: var(--ink-2);
  }
  i {
    width: 18px;
    height: 6px;
    border-radius: 3px;
    background: var(--ink-2);
  }
  .reserved {
    margin-left: 14px;
    background: repeating-linear-gradient(-45deg, color-mix(in oklab, var(--ink-3) 65%, transparent) 0 1.5px, var(--press) 1.5px 4px);
  }
  @media (max-width: 899px) {
    .head {
      display: none;
    }
  }
</style>
