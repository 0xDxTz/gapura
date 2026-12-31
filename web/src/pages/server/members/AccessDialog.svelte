<script lang="ts">
  import ShieldAlert from '@lucide/svelte/icons/shield-alert'
  import type { Member, Perm } from '$lib/api'
  import { Form } from '$lib/form.svelte'
  import { t } from '$lib/i18n'
  import type { LiveServer } from '$lib/live/servers.svelte'
  import { session } from '$lib/live/session.svelte'
  import { href } from '$lib/router/router.svelte'
  import Button from '$ui/Button.svelte'
  import Checkbox from '$ui/Checkbox.svelte'
  import Dialog from '$ui/Dialog.svelte'
  import Field from '$ui/Field.svelte'
  import FormError from '$ui/FormError.svelte'
  import Segmented from '$ui/Segmented.svelte'
  import TextInput from '$ui/TextInput.svelte'
  import { GROUPS, levelOf, LEVELS, toggle, type Level } from './access'

  /** Who gets in and what they may do. Without `member` it adds one. */
  interface Props {
    member?: Member
    server: LiveServer
    save: (login: string, permissions: string[]) => Promise<unknown>
    onclose: () => void
  }
  let { member, server, save, onclose }: Props = $props()

  // svelte-ignore state_referenced_locally
  const had = member?.permissions ?? []
  let login = $state('')
  let perms = $state.raw<string[]>(had.length ? had : LEVELS.viewer.filter((perm) => server.can(perm)))
  const form = new Form()
  const id = $props.id()

  /** What the member already has may stay, even if it is not ours to give. */
  const mine = (perm: Perm) => server.can(perm) || had.includes(perm)
  const lacking = $derived(GROUPS.some(([, list]) => list.some((perm) => !mine(perm))))

  const level = $derived(levelOf(perms) ?? 'custom')
  const levels = $derived([
    ...(Object.keys(LEVELS) as Level[]).filter((l) => LEVELS[l].every(mine)).map((value) => ({ value, label: t(`members.level.${value}`) })),
    { value: 'custom' as const, label: t('members.level.custom') },
  ])
  const pick = (value: Level | 'custom') => {
    if (value !== 'custom') perms = LEVELS[value]
  }
</script>

<Dialog open title={member ? t('members.title', { name: member.username }) : t('members.add')} width={600} locked={form.busy} {onclose}>
  <form novalidate {id} onsubmit={form.submit(async () => { await save(login.trim(), perms); onclose() })}>
    {#if !member}
      <Field label={t('members.add.login')} hint={t('members.add.login.hint')} error={form.fields.login}>
        <TextInput bind:value={login} autofocus required autocomplete="off" autocapitalize="off" spellcheck={false} />
      </Field>
      {#if session.admin}<p class="new"><a href={href('admin.users', undefined, { add: '1' })}>{t('members.add.new')}</a></p>{/if}
    {/if}
    <div class="level">
      <Segmented label={t('members.level')} bind:value={() => level, pick} options={levels} />
      <p>{t(`members.level.${level}.text`)}</p>
    </div>
    <div class="groups">
      {#each GROUPS as [group, list] (group)}
        <fieldset>
          <legend>{t(`members.group.${group}`)}</legend>
          {#each list as perm (perm)}
            <Checkbox
              label={t(`members.perm.${perm}`)}
              disabled={!mine(perm)}
              bind:checked={() => perms.includes(perm), (on) => (perms = toggle(perms, perm, on))}
            />
          {/each}
        </fieldset>
      {/each}
    </div>
    {#if perms.includes('files.write')}<p class="note"><ShieldAlert size={16} />{t('members.files.note')}</p>{/if}
    {#if lacking}<p class="note">{t('members.lacking')}</p>{/if}
    {#if !perms.length}<p class="note">{t('members.none')}</p>{/if}
    <FormError message={form.message || form.fields.permissions || ''} />
  </form>
  {#snippet actions()}
    <Button onclick={onclose} disabled={form.busy}>{t('ui.cancel')}</Button>
    <Button type="submit" form={id} variant="primary" busy={form.busy} disabled={!perms.length}>{t(member ? 'members.save' : 'members.add')}</Button>
  {/snippet}
</Dialog>

<style>
  form {
    display: grid;
    gap: 20px;
    padding-top: 6px;
  }
  .level {
    display: grid;
    gap: 8px;
    min-width: 0;
  }
  p {
    color: var(--ink-2);
  }
  .groups {
    columns: 2;
    column-gap: 28px;
  }
  fieldset {
    break-inside: avoid;
    padding-bottom: 16px;
  }
  legend {
    padding: 0 0 4px;
    font-size: var(--t-13);
    font-weight: 600;
    color: var(--ink-3);
  }
  .new {
    margin-top: -14px;
    font-size: var(--t-13);
  }
  .note {
    display: flex;
    gap: 8px;
    font-size: var(--t-13);
  }
  .note :global(svg) {
    margin-top: 1px;
    color: var(--warn);
  }
  @media (max-width: 599px) {
    .groups {
      columns: 1;
    }
  }
</style>
