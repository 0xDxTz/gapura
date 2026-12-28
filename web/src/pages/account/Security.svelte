<script lang="ts">
  import { t } from '$lib/i18n'
  import EmptyState from '$ui/EmptyState.svelte'
  import PageHeader from '$ui/PageHeader.svelte'
</script>

<PageHeader title={t('account.security')} />
<EmptyState text={t('stub')} />
