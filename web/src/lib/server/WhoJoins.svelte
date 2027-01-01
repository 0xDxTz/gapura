<script lang="ts">
  import { Form } from '$lib/form.svelte'
  import { t } from '$lib/i18n'
  import type { OpenServer } from '$lib/live/server.svelte'
  import { href } from '$lib/router/router.svelte'
  import Button from '$ui/Button.svelte'
  import Field from '$ui/Field.svelte'
  import FormError from '$ui/FormError.svelte'
  import TextInput from '$ui/TextInput.svelte'
  import { addToList, type GuideId } from './joining'

  /** Who the server lets in, said before the address is sent. `list` is what it was last set to, see api.Invite. */
  let { server, guide, list }: { server: OpenServer; guide: GuideId; list: 'on' | 'off' } = $props()
  const live = $derived(server.live!)

  const setting = $derived(server.detail?.template.variables.find((v) => v.key === 'WHITELIST' || v.key === 'ALLOWLIST')?.key)
  /** Only a running game listens to its console. */
  const mayAdd = $derived(live.can('console.write') && live.phase === 'running')

  let name = $state('')
  let told = $state('')
  const command = $derived(addToList(guide, name))
  const form = new Form()
  const add = form.submit(async () => {
    if (!command) return
    await server.command(command)
    told = name.trim()
    name = ''
  })
</script>

{#if list === 'on'}
  <div>
    <p><b>{t('invite.list.on')}</b> {t('invite.list.on.text')}</p>
    {#if mayAdd}
      <form onsubmit={add} novalidate>
        <Field label={t('invite.list.name')} hint={told ? t('invite.list.told', { name: told }) : undefined}>
          <div class="row">
            <TextInput bind:value={name} maxlength={32} autocomplete="off" autocapitalize="off" spellcheck={false} />
            <Button type="submit" busy={form.busy} disabled={!command}>{t('invite.list.add')}</Button>
          </div>
        </Field>
        <FormError message={form.message} />
      </form>
    {/if}
  </div>
{:else}
  <p>
    <!-- The console of Bedrock changes this without a trace, so neither state is a promise for it. -->
    <b>{t(guide === 'bedrock' ? 'invite.list.off.set' : 'invite.list.off')}</b>
    {#if setting && live.can('settings.write')}
      <a href={href('server.settings', { id: server.id }, { variable: setting })}>{t('invite.list.change')}</a>
    {/if}
  </p>
{/if}

<style>
  b {
    font-weight: 600;
  }
  form {
    max-width: 360px;
    margin-top: 10px;
  }
  .row {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
    gap: 8px;
  }
</style>
