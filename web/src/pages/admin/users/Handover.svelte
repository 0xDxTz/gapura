<script lang="ts">
  import { t } from '$lib/i18n'
  import Copy from '$ui/Copy.svelte'

  /** The panel sends no mail, so the admin passes the sign-in details on. */
  let { username, password }: { username: string; password: string } = $props()
  const text = $derived(`${location.origin}\n${t('setup.username')}: ${username}\n${t('setup.password')}: ${password}`)
</script>

<div>
  <p>{t('users.handover', { name: username })}</p>
  <Copy value={text} block />
  <p class="small">{t('users.handover.text')}</p>
</div>

<style>
  div {
    display: grid;
    gap: 14px;
  }
  p {
    color: var(--ink-2);
  }
  .small {
    font-size: var(--t-13);
  }
</style>
