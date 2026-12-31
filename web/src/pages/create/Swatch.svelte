<script lang="ts">
  import BadgeCheck from '@lucide/svelte/icons/badge-check'
  import type { TemplateSummary } from '$lib/api'
  import { t } from '$lib/i18n'
  import { href } from '$lib/router/router.svelte'
  import { systemNames } from '$lib/server/systems'
  import Emblem from '$ui/Emblem.svelte'

  /** One bolt of cloth on the shelf: a small version of the band the server will wear. */
  interface Props {
    template: TemplateSummary
    /** No node can run it: it says what it needs instead of leading anywhere. */
    unfit?: boolean
  }
  let { template, unfit = false }: Props = $props()
</script>

<svelte:element this={unfit ? 'div' : 'a'} class={{ swatch: true, unfit }} href={unfit ? undefined : href('server.create', undefined, { template: template.id })}>
  <span class="cloth"><Emblem kind="band" seed={template.id} color={template.color} /></span>
  <span class="stone">
    <Emblem seed={template.id} color={template.color} size={44} />
    <span class="words">
      <span class="name">
        <b class="clip">{template.name}</b>
        {#if template.verified}
          <BadgeCheck size={15} strokeWidth={2} /><span class="sr">{t('template.verified')}</span>
        {:else}
          <i>{t('template.unverified')}</i>
        {/if}
      </span>
      {#if template.game !== template.name}<span class="game clip">{template.game}</span>{/if}
      {#if unfit}
        <small>{t('create.needs', { systems: systemNames(template.systems) })}</small>
      {:else}
        <small class={{ long: template.game === template.name }} title={template.description}>{template.description}</small>
      {/if}
    </span>
  </span>
</svelte:element>

<style>
  .swatch {
    position: relative;
    display: flex;
    height: 104px;
    overflow: hidden;
    border: 1px solid var(--line);
    border-radius: var(--r-panel);
    color: var(--ink);
    text-decoration: none;
    transition: border-color var(--quick);
  }
  .unfit {
    color: var(--ink-3);
  }
  .unfit .cloth {
    opacity: 0.35;
  }
  .cloth {
    position: absolute;
    inset: 0 0 0 auto;
    width: 45%;
  }
  /* The same stepped edge as on a server's page. It gives way a little under the pointer. */
  .stone {
    --step: 9px;
    position: relative;
    display: flex;
    align-items: center;
    gap: 14px;
    width: calc(100% - 40px);
    padding: 0 calc(var(--step) * 4 + 4px) 0 16px;
    background: var(--surface);
    clip-path: polygon(
      0 0,
      calc(100% - 3 * var(--step)) 0,
      calc(100% - 3 * var(--step)) 25%,
      calc(100% - 2 * var(--step)) 25%,
      calc(100% - 2 * var(--step)) 50%,
      calc(100% - var(--step)) 50%,
      calc(100% - var(--step)) 75%,
      100% 75%,
      100% 101%,
      0 101%
    );
    transition: clip-path var(--calm) var(--ease);
  }
  .words {
    display: grid;
    min-width: 0;
    line-height: 1.4;
  }
  .name {
    display: flex;
    align-items: center;
    gap: 6px;
    min-width: 0;
    font-size: var(--t-16);
    letter-spacing: -0.01em;
  }
  b {
    font-weight: 600;
  }
  .name > :global(svg) {
    color: var(--ink-3);
  }
  i {
    flex: none;
    font-style: normal;
    font-size: var(--t-12);
    letter-spacing: 0;
    color: var(--ink-3);
  }
  .game {
    font-size: var(--t-13);
    color: var(--ink-2);
  }
  small {
    display: -webkit-box;
    -webkit-line-clamp: 1;
    line-clamp: 1;
    -webkit-box-orient: vertical;
    overflow: hidden;
    font-size: var(--t-13);
    color: var(--ink-3);
  }
  .long {
    -webkit-line-clamp: 2;
    line-clamp: 2;
    color: var(--ink-2);
  }
  @media (hover: hover) {
    a.swatch:hover {
      border-color: var(--edge);
    }
    a.swatch:hover .stone {
      clip-path: polygon(
        0 0,
        calc(100% - 4.6 * var(--step)) 0,
        calc(100% - 4.6 * var(--step)) 25%,
        calc(100% - 3.2 * var(--step)) 25%,
        calc(100% - 3.2 * var(--step)) 50%,
        calc(100% - 1.8 * var(--step)) 50%,
        calc(100% - 1.8 * var(--step)) 75%,
        calc(100% - 0.4 * var(--step)) 75%,
        calc(100% - 0.4 * var(--step)) 101%,
        0 101%
      );
    }
  }
</style>
