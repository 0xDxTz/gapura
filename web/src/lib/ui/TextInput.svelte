<script lang="ts">
  import type { HTMLInputAttributes } from 'svelte/elements'
  import { fieldAttrs } from './field'

  interface Props extends Omit<HTMLInputAttributes, 'value' | 'size'> {
    value: string
    /** Addresses, codes, paths. */
    mono?: boolean
    element?: HTMLInputElement
  }
  let { value = $bindable(), mono = false, type = 'text', element = $bindable(), ...rest }: Props = $props()
  const attrs = fieldAttrs()
</script>

<input {...attrs()} {...rest} {type} class={['control', mono && 'code']} bind:value bind:this={element} />

<style>
  .code {
    font-family: var(--mono);
    font-size: var(--t-13);
  }
  @media (pointer: coarse) {
    .code {
      font-size: var(--t-16);
    }
  }
</style>
