<script lang="ts">
  import { fmt } from '$lib/i18n'
  import { now } from '$lib/live/now.svelte'

  /** "5 minutes ago", kept current; the exact time on hover. */
  let { at }: { at: string } = $props()
</script>

<time datetime={at} title={fmt.dateTime(at)}>{fmt.relative(at, now.at)}</time>
