<script lang="ts">
  import Eye from '@lucide/svelte/icons/eye'
  import EyeOff from '@lucide/svelte/icons/eye-off'
  import type { Database } from '$lib/api'
  import { t } from '$lib/i18n'
  import Copy from '$ui/Copy.svelte'

  /** What a plugin asks for, one by one and as the single line some of them want. */
  let { database }: { database: Database } = $props()

  let shown = $state(false)
  const DOTS = '••••••••••••'
  const where = $derived(`${database.host}:${database.port}/${database.name}`)
  const jdbc = $derived(`jdbc:mysql://${where}`)
  const login = $derived(database.password && `${encodeURIComponent(database.username)}:${encodeURIComponent(database.password)}`)
</script>

<div class="details">
  <dl>
    <dt>{t('databases.address')}</dt>
    <dd><Copy value={database.host} /></dd>
    <dt>{t('databases.port')}</dt>
    <dd><Copy value={String(database.port)} /></dd>
    <dt>{t('databases.database')}</dt>
    <dd><Copy value={database.name} /></dd>
    <dt>{t('databases.user')}</dt>
    <dd><Copy value={database.username} /></dd>
    <dt>{t('databases.password')}</dt>
    <dd>
      {#if database.password}
        <Copy value={database.password} text={shown ? database.password : DOTS} />
        <button type="button" aria-label={t('ui.password.show')} aria-pressed={shown} onclick={() => (shown = !shown)}>
          {#if shown}<EyeOff size={16} />{:else}<Eye size={16} />{/if}
        </button>
      {:else}<span class="hidden">{t('databases.password.denied')}</span>{/if}
    </dd>
  </dl>
  <div class="lines">
    <h2>{t('databases.lines')}</h2>
    <Copy block value={jdbc} />
    {#if login}<Copy block value="mysql://{login}@{where}" text={shown ? `mysql://${login}@${where}` : `mysql://${database.username}:${DOTS}@${where}`} />{/if}
    <p>{t('databases.lines.text')}</p>
  </div>
</div>

<style>
  .details {
    display: grid;
    grid-template-columns: minmax(0, 1fr) minmax(0, 1.15fr);
    gap: 24px 40px;
    padding: 4px 18px 22px 52px;
  }
  dl {
    display: grid;
    grid-template-columns: max-content minmax(0, 1fr);
    align-content: start;
    gap: 9px 20px;
  }
  dt,
  h2 {
    font-size: var(--t-13);
    font-weight: 400;
    color: var(--ink-3);
  }
  dt {
    line-height: 24px;
  }
  dd {
    display: flex;
    align-items: center;
    gap: 6px;
    min-width: 0;
    min-height: 24px;
  }
  dd :global(button) {
    min-width: 0;
    color: var(--ink);
  }
  /* Someone may have to type it on another device: all of it, on two lines if need be. */
  dd :global(.mono) {
    white-space: normal;
    overflow-wrap: anywhere;
  }
  dd > button {
    display: grid;
    place-items: center;
    flex: none;
    width: 28px;
    height: 24px;
    border-radius: var(--r-small);
    color: var(--ink-3);
  }
  dd > button:hover {
    background: var(--raised);
    color: var(--ink);
  }
  .hidden,
  p {
    font-size: var(--t-13);
    color: var(--ink-3);
  }
  .lines {
    display: grid;
    align-content: start;
    gap: 8px;
  }
  @media (max-width: 899px) {
    .details {
      grid-template-columns: minmax(0, 1fr);
      padding: 4px 14px 20px;
    }
  }
  @media (pointer: coarse) {
    dd,
    dd > button {
      min-height: 36px;
    }
    dt {
      line-height: 36px;
    }
    dl {
      gap: 0 20px;
    }
  }
</style>
