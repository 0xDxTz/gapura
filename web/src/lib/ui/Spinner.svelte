<script lang="ts">
  let { size = 16 }: { size?: number } = $props()
</script>

<svg class="spin" width={size} height={size} viewBox="0 0 16 16" aria-hidden="true">
  <circle cx="8" cy="8" r="6" />
  <path d="M8 2a6 6 0 0 1 6 6" />
</svg>

<style>
  .spin {
    fill: none;
    stroke: currentColor;
    stroke-width: 2;
    stroke-linecap: round;
    animation: spin 0.9s linear infinite;
  }
  circle {
    opacity: 0.25;
  }
  @keyframes spin {
    to {
      transform: rotate(1turn);
    }
  }
</style>
