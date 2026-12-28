<script lang="ts">
  import { t } from '$lib/i18n'
  import Field from '$ui/Field.svelte'
  import Fold from '$ui/Fold.svelte'
  import PasswordInput from '$ui/PasswordInput.svelte'
  import TextInput from '$ui/TextInput.svelte'
  import { untrack } from 'svelte'

  /** A bot that speaks and the chat it speaks in, with how to come by both. */
  interface Props {
    token: string
    chat: string
    fields: Record<string, string>
    /** There is a saved token, so the field may stay empty. */
    kept: boolean
  }
  let { token = $bindable(), chat = $bindable(), fields, kept }: Props = $props()
</script>

<div class="pair">
  <Field label={t('webhooks.telegram.token')} hint={kept ? t('storage.secret.kept') : undefined} error={fields.bot_token}>
    <PasswordInput bind:value={token} autocomplete="off" placeholder={kept ? '••••••••••••' : '123456:ABC-DEF…'} />
  </Field>
  <Field label={t('webhooks.telegram.chat')} error={fields.chat_id}>
    <TextInput bind:value={chat} mono autocomplete="off" spellcheck={false} placeholder="-1001234567890" />
  </Field>
</div>
<Fold title={t('webhooks.telegram.how')} open={untrack(() => !kept)}>
  <ol>
    <li>{t('webhooks.telegram.how.bot')} <a href="https://t.me/BotFather" target="_blank" rel="noreferrer">@BotFather</a></li>
    <li>{t('webhooks.telegram.how.add')}</li>
    <li>
      {t('webhooks.telegram.how.id')}
      {#if /^\d+:[\w-]+$/.test(token.trim())}
        <a href="https://api.telegram.org/bot{token.trim()}/getUpdates" target="_blank" rel="noreferrer">getUpdates</a>
      {:else}<span class="mono">https://api.telegram.org/bot&lt;token&gt;/getUpdates</span>{/if}
    </li>
  </ol>
</Fold>

<style>
  .pair {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(200px, 100%), 1fr));
    gap: 18px 16px;
  }
  ol {
    display: grid;
    gap: 8px;
    margin-top: -10px;
    padding-left: 44px;
    list-style: decimal;
    font-size: var(--t-13);
    color: var(--ink-2);
    overflow-wrap: anywhere;
  }
</style>
