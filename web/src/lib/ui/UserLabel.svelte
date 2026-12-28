<script lang="ts">
  import { t } from '$lib/i18n'
  import { session } from '$lib/live/session.svelte'

  /** A person's name, without a picture. Marks yourself and, when given, admins. */
  let { name, id, email, role }: { name: string; id?: string; email?: string; role?: string } = $props()
</script>

<span class="user">
  <span class="name">
    <b class="clip">{name}</b>
    {#if id && id === session.user?.id}<i>{t('user.you')}</i>{/if}
    {#if role === 'admin'}<i>{t('user.admin')}</i>{/if}
  </span>
  {#if email}<small class="clip">{email}</small>{/if}
</span>

<style>
  .user {
    display: inline-grid;
    min-width: 0;
    line-height: 1.35;
  }
  .name {
    display: flex;
    align-items: baseline;
    gap: 6px;
    min-width: 0;
  }
  b {
    font-weight: 600;
  }
  i {
    font-style: normal;
    font-weight: 400;
    font-size: var(--t-12);
    color: var(--ink-3);
  }
  small {
    font-weight: 400;
    font-size: var(--t-13);
    color: var(--ink-2);
  }
</style>
