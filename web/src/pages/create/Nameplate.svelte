<script lang="ts">
  import BadgeCheck from '@lucide/svelte/icons/badge-check'
  import ChevronLeft from '@lucide/svelte/icons/chevron-left'
  import type { TemplateSummary } from '$lib/api'
  import { t } from '$lib/i18n'
  import { href } from '$lib/router/router.svelte'
  import Cloth from '$lib/server/Cloth.svelte'
  import type { Snippet } from 'svelte'

  /** The head of the server's page as it will be, with the name still to be written. */
  interface Props {
    summary: TemplateSummary
    emblem: string
    name: string
    error?: string
    /** Stands on the cloth. */
    children: Snippet
  }
  let { summary, emblem, name = $bindable(), error, children }: Props = $props()
  const id = $props.id()
  const focus = matchMedia('(pointer: fine)').matches
</script>

<a class="back" href={href('server.create')}><ChevronLeft size={16} />{t('create.all')}</a>
<Cloth seed={emblem} color={summary.color} actions={children}>
  <h1 class="sr">{t('create.heading', { name: summary.name })}</h1>
  <!-- svelte-ignore a11y_autofocus -->
  <input
    bind:value={name}
    aria-label={t('create.name')}
    placeholder={t('create.name')}
    aria-invalid={!!error || undefined}
    aria-describedby={error ? `${id}-error` : undefined}
    maxlength={100}
    autocomplete="off"
    spellcheck={false}
    autofocus={focus}
  />
  {#if error}
    <p id="{id}-error" class="error" role="alert">{error}</p>
  {:else}
    <p>
      <span class="clip">{summary.game === summary.name ? summary.name : `${summary.name} · ${summary.game}`}</span>
      {#if summary.verified}<BadgeCheck size={15} /><span class="sr">{t('template.verified')}</span>{/if}
    </p>
  {/if}
</Cloth>

<style>
  .back {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    margin: 0 0 14px -4px;
    font-weight: 600;
    font-size: var(--t-13);
    color: var(--ink-2);
    text-decoration: none;
  }
  .back:hover {
    color: var(--ink);
  }
  input {
    width: 100%;
    padding: 2px 0 6px;
    border: 0;
    border-bottom: 1px solid var(--edge);
    border-radius: 0;
    background: none;
    outline: none;
    font-size: var(--t-28);
    font-weight: 650;
    letter-spacing: -0.02em;
    line-height: 1.25;
    text-overflow: ellipsis;
  }
  input::placeholder {
    color: var(--ink-3);
    font-weight: 500;
    opacity: 1;
  }
  input:focus {
    border-bottom-color: var(--gold-ink);
    box-shadow: 0 1px 0 var(--gold-ink);
  }
  input[aria-invalid='true'] {
    border-bottom-color: var(--bad);
  }
  p {
    display: flex;
    align-items: center;
    gap: 6px;
    min-width: 0;
    margin-top: 7px;
    font-size: var(--t-13);
    color: var(--ink-2);
  }
  p > :global(svg) {
    color: var(--ink-3);
  }
  .error {
    color: var(--bad);
  }
  @media (max-width: 719px) {
    input {
      font-size: 1.375rem;
    }
  }
</style>
