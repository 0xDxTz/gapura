<script lang="ts">
  import type { HTMLTextareaAttributes } from 'svelte/elements'
  import { fieldAttrs } from './field'

  interface Props extends Omit<HTMLTextareaAttributes, 'value'> {
    value: string
    mono?: boolean
  }
  let { value = $bindable(), mono = false, rows = 3, ...rest }: Props = $props()
  const attrs = fieldAttrs()
</script>

<textarea {...attrs()} {...rest} {rows} class={['control', mono && 'mono']} bind:value></textarea>
