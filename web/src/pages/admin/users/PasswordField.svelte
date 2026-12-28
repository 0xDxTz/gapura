<script lang="ts">
  import Dices from '@lucide/svelte/icons/dices'
  import { t } from '$lib/i18n'
  import Field from '$ui/Field.svelte'
  import IconButton from '$ui/IconButton.svelte'
  import TextInput from '$ui/TextInput.svelte'
  import { newPassword } from './password'

  /** A first password for someone else: readable, because it has to be passed on. */
  let { value = $bindable(), error }: { value: string; error?: string } = $props()
</script>

<Field label={t('users.password.first')} hint={t('users.password.hint')} {error}>
  <div>
    <TextInput bind:value mono autocomplete="off" autocapitalize="off" spellcheck={false} />
    <IconButton icon={Dices} variant="plain" label={t('users.password.another')} onclick={() => (value = newPassword())} />
  </div>
</Field>

<style>
  div {
    display: flex;
    gap: 8px;
  }
</style>
