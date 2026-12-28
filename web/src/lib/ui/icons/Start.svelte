<script lang="ts">
  // Solid, like on every player ever made.
  let { size = 16 }: { size?: number | string; strokeWidth?: number | string } = $props()
</script>

<svg width={size} height={size} viewBox="0 0 16 16" fill="currentColor" aria-hidden="true">
  <path d="M4 2.9v10.2a.9.9 0 0 0 1.37.77l8.3-5.1a.9.9 0 0 0 0-1.54l-8.3-5.1A.9.9 0 0 0 4 2.9z" />
</svg>
