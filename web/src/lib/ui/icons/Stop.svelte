<script lang="ts">
  // Solid: an outlined square looks like an empty checkbox.
  let { size = 16 }: { size?: number | string; strokeWidth?: number | string } = $props()
</script>

<svg width={size} height={size} viewBox="0 0 16 16" fill="currentColor" aria-hidden="true">
  <rect x="2.6" y="2.6" width="10.8" height="10.8" rx="1.8" />
</svg>
