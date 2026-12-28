<script lang="ts">
  import type { PasswordLink } from '$lib/api'
  import { t } from '$lib/i18n'
  import Copy from '$ui/Copy.svelte'

  /** The panel sends no mail, so the admin passes the link on. Nobody but its receiver learns the password. */
  let { username, link }: { username: string; link: PasswordLink } = $props()
</script>

<div>
  <p>{t('users.link.text', { name: username })}</p>
  <Copy value={link.url} block />
</div>

<style>
  div {
    display: grid;
    gap: 14px;
  }
  p {
    color: var(--ink-2);
  }
</style>
