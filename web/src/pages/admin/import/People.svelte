<script lang="ts">
  import LinkIcon from '@lucide/svelte/icons/link'
  import { api, ApiError, type ImportUser, type PasswordLink } from '$lib/api'
  import { i18n, t } from '$lib/i18n'
  import { href } from '$lib/router/router.svelte'
  import { toasts } from '$lib/toasts.svelte'
  import Button from '$ui/Button.svelte'
  import Copy from '$ui/Copy.svelte'
  import Rows from '$ui/Rows.svelte'

  /** Accounts an import made. Nobody can sign in yet, so each needs a link to choose a password. */
  let { users }: { users: ImportUser[] } = $props()

  const made = $derived(users.filter((u) => u.state === 'created' && u.user_id))
  const failed = $derived(users.filter((u) => u.state === 'failed'))
  let links = $state<Record<string, PasswordLink>>({})
  let busy = $state('')
  const text = $derived(made.filter((u) => links[u.source_id]).map((u) => `${u.username}: ${links[u.source_id]!.url}`).join('\n'))

  async function make(list: ImportUser[], mark: string) {
    busy = mark
    try {
      for (const u of list) links[u.source_id] = await api.users.passwordLink(u.user_id!)
    } catch (e) {
      toasts.error(e instanceof ApiError ? e.message : t('error.internal'))
    }
    busy = ''
  }
</script>

{#if made.length || failed.length}
  <section>
    <div class="head">
      <div>
        <h2>{t('import.new_people')}</h2>
        <p>{t('import.new_people.text')}</p>
      </div>
      {#if made.length > 1}
        <Button size="small" busy={busy === '*'} disabled={!!busy && busy !== '*'} onclick={() => make(made.filter((u) => !links[u.source_id]), '*')}>
          {t('import.links.all')}
        </Button>
      {/if}
    </div>
    <Rows label={t('import.new_people')} rows={[...made, ...failed]} rowKey={(u) => u.source_id}>
      {#snippet row(u)}
        {const link = $derived(links[u.source_id])}
        <article>
          <div>
            <h3 class="clip">{#if u.user_id}<a href={href('admin.user', { id: u.user_id })}>{u.username}</a>{:else}{u.username}{/if}</h3>
            <p class="clip">{u.email}</p>
          </div>
          {#if u.state === 'failed'}
            <p class="bad">{i18n.server(u.error ?? '')}</p>
          {:else if link}
            <Copy value={link.url} />
          {:else}
            <Button size="small" icon={LinkIcon} busy={busy === u.source_id} disabled={!!busy && busy !== u.source_id} onclick={() => make([u], u.source_id)}>{t('users.link')}</Button>
          {/if}
        </article>
      {/snippet}
    </Rows>
    {#if made.length > 1 && made.every((u) => links[u.source_id])}
      <div class="all">
        <p>{t('import.links.text')}</p>
        <Copy value={text} block />
      </div>
    {/if}
  </section>
{/if}

<style>
  section {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 12px;
  }
  .head {
    display: flex;
    flex-wrap: wrap;
    align-items: end;
    justify-content: space-between;
    gap: 10px 24px;
  }
  .head div {
    flex: 1 1 300px;
  }
  h2 {
    font-size: var(--t-16);
    font-weight: 650;
  }
  p {
    font-size: var(--t-13);
    color: var(--ink-2);
  }
  .head p {
    max-width: 70ch;
    font-size: var(--t-14);
  }
  article {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 6px 24px;
    min-height: 60px;
    padding: 10px 14px 10px 18px;
  }
  article > div {
    flex: 1 1 200px;
    min-width: 0;
  }
  article > :global(button) {
    min-width: 0;
  }
  h3 {
    font-weight: 600;
  }
  h3 a {
    color: inherit;
    text-decoration: none;
  }
  h3 a:hover {
    text-decoration: underline;
  }
  .bad {
    color: var(--bad);
  }
  .all {
    display: grid;
    gap: 8px;
    margin-top: 6px;
  }
  @media (max-width: 599px) {
    article {
      flex-wrap: wrap;
    }
  }
</style>
