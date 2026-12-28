<script lang="ts">
  import { t } from '$lib/i18n'
  import EmptyState from '$ui/EmptyState.svelte'
  import PageHeader from '$ui/PageHeader.svelte'
</script>

<PageHeader title={t('nav.activity')} />
<EmptyState text={t('stub')} />
