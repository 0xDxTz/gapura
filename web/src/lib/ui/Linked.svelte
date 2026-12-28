<script lang="ts">
  /** Text from a template or a person, with its web addresses made clickable. */
  let { text }: { text: string } = $props()
  const parts = $derived(text.split(/(https?:\/\/[^\s)]*[^\s).,;:])/))
</script>

{#each parts as part, i (i)}{#if i % 2}<a href={part} target="_blank" rel="noreferrer">{part.replace(/^https?:\/\//, '')}</a>{:else}{part}{/if}{/each}
