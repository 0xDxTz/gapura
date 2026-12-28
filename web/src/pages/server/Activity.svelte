<script lang="ts">
  import { SERVER_GROUPS } from '$lib/activity'
  import { api } from '$lib/api'
  import { useServer } from '$lib/live/server.svelte'
  import ActivityFeed from '$lib/server/ActivityFeed.svelte'

  const { id } = useServer()
</script>

<ActivityFeed groups={SERVER_GROUPS} load={(query) => api.servers.activity(id, query)} />
