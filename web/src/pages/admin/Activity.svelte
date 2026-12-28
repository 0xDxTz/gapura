<script lang="ts">
  import { ALL_GROUPS } from '$lib/activity'
  import { api } from '$lib/api'
  import { t } from '$lib/i18n'
  import ActivityFeed from '$lib/server/ActivityFeed.svelte'
  import PageHeader from '$ui/PageHeader.svelte'
</script>

<svelte:head><title>{t('nav.activity')}</title></svelte:head>

<PageHeader title={t('nav.activity')} text={t('nav.activity.text')} />
<ActivityFeed named groups={ALL_GROUPS} load={(query) => api.activity(query)} />
