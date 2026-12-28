<script lang="ts">
  import { api, type CreatedWebhook, type Webhook } from '$lib/api'
  import { Form } from '$lib/form.svelte'
  import { t } from '$lib/i18n'
  import { toasts } from '$lib/toasts.svelte'
  import Button from '$ui/Button.svelte'
  import Dialog from '$ui/Dialog.svelte'
  import Field from '$ui/Field.svelte'
  import FormError from '$ui/FormError.svelte'
  import Segmented from '$ui/Segmented.svelte'
  import TextInput from '$ui/TextInput.svelte'
  import { untrack } from 'svelte'
  import EventPicker from './EventPicker.svelte'
  import { PROBLEMS, scopeOf, type Scope } from './events'
  import TelegramFields from './TelegramFields.svelte'
  import Verify from './Verify.svelte'

  /** Adds or changes a webhook. Mounted while it is open. */
  interface Props {
    webhook?: Webhook
    onclose: () => void
    onsaved: () => void
  }
  let { webhook, onclose, onsaved }: Props = $props()
  const id = $props.id()

  const start = untrack(() => webhook)
  let name = $state(start?.name ?? '')
  let url = $state(start?.url ?? '')
  let format = $state<string>(start?.format ?? 'json')
  let botToken = $state('')
  let chatId = $state(start?.chat_id ?? '')
  let events = $state.raw<string[]>(start?.events ?? PROBLEMS)
  let scope = $state<Scope>(scopeOf(start?.events ?? PROBLEMS))
  let made = $state.raw<CreatedWebhook | null>(null)

  /** Pasting a Discord address answers the next question too. */
  function typed() {
    if (/^https:\/\/(\w+\.)?discord(app)?\.com\/api\/webhooks\//.test(url)) format = 'discord'
  }
  function choose(next: Scope) {
    if (next === 'all') events = ['*']
    else if (next === 'problems' || events.includes('*')) events = PROBLEMS
  }

  const form = new Form()
  const save = form.submit(async () => {
    const common = { name, format, events, enabled: webhook?.enabled ?? true }
    const values = format === 'telegram' ? { ...common, url: '', bot_token: botToken.trim() || undefined, chat_id: chatId.trim() } : { ...common, url }
    const created = webhook ? null : await api.webhooks.create(values)
    if (webhook) await api.webhooks.update(webhook.id, values)
    onsaved()
    // Discord and Telegram check no signature, so a secret would only be a riddle.
    if (created && format === 'json') made = created
    else {
      toasts.ok(t('webhooks.saved'))
      onclose()
    }
  })
</script>

<Dialog
  open
  title={made ? t('webhooks.secret') : t(webhook ? 'webhooks.edit' : 'webhooks.add')}
  width={made ? 760 : 580}
  locked={form.busy}
  {onclose}
>
  {#if made}
    <Verify secret={made.secret} />
  {:else}
    <form novalidate {id} class="stack" onsubmit={save}>
      <Field label={t('nodes.name')} error={form.fields.name}>
        <TextInput bind:value={name} autofocus={!webhook} autocomplete="off" placeholder={t('webhooks.name.hint')} />
      </Field>
      <div class="group">
        <b>{t('webhooks.format')}</b>
        <Segmented
          label={t('webhooks.format')}
          bind:value={format}
          options={[
            { value: 'json', label: 'JSON' },
            { value: 'discord', label: 'Discord' },
            { value: 'telegram', label: 'Telegram' },
          ].filter((o) => !start || (o.value === 'telegram') === (start.format === 'telegram'))}
        />
        <p>{t(`webhooks.format.${format as 'json' | 'discord' | 'telegram'}`)}</p>
        {#if form.fields.format}<p class="error" role="alert">{form.fields.format}</p>{/if}
      </div>
      {#if format === 'telegram'}
        <TelegramFields bind:token={botToken} bind:chat={chatId} fields={form.fields} kept={!!start} />
      {:else}
        <Field label={t('webhooks.url')} error={form.fields.url}>
          <TextInput bind:value={url} oninput={typed} mono type="url" autocomplete="off" spellcheck={false} placeholder="https://" />
        </Field>
      {/if}
      <div class="group">
        <b>{t('webhooks.events')}</b>
        <Segmented
          label={t('webhooks.events')}
          bind:value={scope}
          onchange={choose}
          options={[
            { value: 'problems', label: t('webhooks.scope.problems') },
            { value: 'all', label: t('webhooks.scope.all') },
            { value: 'some', label: t('webhooks.scope.some') },
          ]}
        />
        {#if scope === 'some'}<EventPicker bind:events />{:else}<p>{t(scope === 'all' ? 'webhooks.scope.all.text' : 'webhooks.scope.problems.text')}</p>{/if}
        {#if form.fields.events}<p class="error" role="alert">{form.fields.events}</p>{/if}
      </div>
      <FormError message={form.message} />
    </form>
  {/if}
  {#snippet actions()}
    {#if made}
      <Button variant="primary" onclick={onclose}>{t('ui.done')}</Button>
    {:else}
      <Button onclick={onclose} disabled={form.busy}>{t('ui.cancel')}</Button>
      <Button type="submit" form={id} variant="primary" busy={form.busy}>{t(webhook ? 'account.save' : 'webhooks.add')}</Button>
    {/if}
  {/snippet}
</Dialog>

<style>
  .stack {
    display: grid;
    gap: 18px;
  }
  .group {
    display: grid;
    gap: 7px;
  }
  b {
    font-weight: 600;
    font-size: var(--t-13);
  }
  p {
    font-size: var(--t-13);
    color: var(--ink-2);
  }
  .error {
    color: var(--bad);
  }
</style>
