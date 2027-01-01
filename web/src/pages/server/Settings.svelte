<script lang="ts">
  import Hammer from '@lucide/svelte/icons/hammer'
  import RotateCw from '@lucide/svelte/icons/rotate-cw'
  import { api, type Node, type User } from '$lib/api'
  import { Form } from '$lib/form.svelte'
  import { fmt, i18n, t, type Key } from '$lib/i18n'
  import { useServer } from '$lib/live/server.svelte'
  import { session } from '$lib/live/session.svelte'
  import { router } from '$lib/router/router.svelte'
  import { freeMemory, limitProblems, quotaRoom, type Room } from '$lib/server/limits'
  import { guideFor, portIsGuess, PUBLIC_ADDRESS } from '$lib/server/joining'
  import LimitsFields from '$lib/server/LimitsFields.svelte'
  import PortFields from '$lib/server/PortFields.svelte'
  import { power } from '$lib/server/power'
  import VariableField from '$lib/server/VariableField.svelte'
  import { toasts } from '$lib/toasts.svelte'
  import Button from '$ui/Button.svelte'
  import Checkbox from '$ui/Checkbox.svelte'
  import Emblem from '$ui/Emblem.svelte'
  import EmblemPicker from '$ui/EmblemPicker.svelte'
  import Field from '$ui/Field.svelte'
  import Notice from '$ui/Notice.svelte'
  import NumberInput from '$ui/NumberInput.svelte'
  import SaveBar from '$ui/SaveBar.svelte'
  import Select from '$ui/Select.svelte'
  import Skeleton from '$ui/Skeleton.svelte'
  import TextArea from '$ui/TextArea.svelte'
  import TextInput from '$ui/TextInput.svelte'
  import { tick } from 'svelte'
  import { apply, fieldsOf, patchOf, type Changes } from './settings/changes'
  import Danger from './settings/Danger.svelte'
  import PublicPage from './settings/PublicPage.svelte'
  import ReinstallDialog from './settings/ReinstallDialog.svelte'
  import Section from './settings/Section.svelte'
  import StartCommand from './settings/StartCommand.svelte'
  import TransferDialog from './settings/TransferDialog.svelte'

  const server = useServer()
  const live = $derived(server.live!)
  const detail = $derived(server.detail)
  const write = $derived(live.can('settings.write'))
  const mine = $derived(live.info.owner_id === session.user?.id)

  let changes = $state.raw<Changes>({})
  const base = $derived(detail && fieldsOf(detail))
  const now = $derived(base && apply(base, changes))
  const patch = $derived(base && now ? patchOf(base, now, detail!.start_default) : {})
  const dirty = $derived(Object.keys(patch).length > 0)

  const set = (change: Changes) => (changes = { ...changes, ...change })
  const setVariable = (key: string, value: string) => set({ variables: { ...changes.variables, [key]: value } })
  /** An empty field is no port; the panel says what it wants instead. Derived ports follow the first by themselves. */
  const setPorts = (values: Record<string, number | null>) =>
    set({ ports: Object.fromEntries(Object.entries(values).map(([name, port]) => [name, port ?? 0])) })

  const template = $derived(detail?.template)
  const variables = $derived(template?.variables ?? [])
  const named = (keys: string[]) => variables.filter((v) => keys.includes(v.key)).map((v) => i18n.game(v.name))
  /** "name, memory, Player slots": what the bar at the bottom says is not saved. */
  const summary = $derived(
    Object.keys(patch)
      .flatMap((key) => (key === 'variables' ? named(Object.keys(patch.variables!)) : i18n.text(`activity.setting.${key}` as Key)))
      .join(', '),
  )

  /** A link can lead to one setting: ?variable=PUBLIC_IP. */
  const wanted = $derived(router.query.get('variable'))
  const ready = $derived(!!now)
  $effect(() => {
    if (!wanted || !ready) return
    void tick().then(() => {
      const field = document.querySelector<HTMLElement>(`[data-variable="${CSS.escape(wanted)}"] :is(input, select)`)
      field?.focus({ preventScroll: true })
      field?.scrollIntoView({ block: 'center' })
    })
  })

  const form = new Form()
  /** Saved, but without effect until the game is installed again. */
  let pending = $state.raw<string[]>([])
  let reinstalling = $state(false)
  let moving = $state(false)
  $effect(() => {
    if (live.state === 'installing') pending = []
  })

  const save = form.submit(async () => {
    const wanted = patch
    const again = variables.filter((v) => v.reinstall && v.key in (wanted.variables ?? {})).map((v) => v.name)
    try {
      server.set(await api.servers.update(server.id, wanted))
    } catch (e) {
      // The panel may have saved everything and only failed to tell the node.
      void server.reload()
      throw e
    }
    changes = {}
    pending = [...new Set([...pending, ...again])]
    toasts.ok(t('settings.saved'))
    if (wanted.limits && mine) session.user = await api.account.get() // the quota has more or less room now
  })

  // ---- who and how much ----

  let users = $state.raw<User[]>([])
  let node = $state.raw<Node | null>(null)
  $effect(() => {
    if (!session.admin) return
    // Both only add context; the form works without.
    void api.users.list().then((list) => (users = list), () => {})
    void api.nodes.get(live.info.node_id).then((n) => (node = n), () => {})
  })

  /** Without a quota of their own, people have what an admin gave them. */
  const mayResize = $derived(session.admin || !mine || (session.user?.quota.servers ?? 0) > 0)
  /** A member cannot know the owner's quota; the panel answers when it does not fit. */
  const room = $derived<Room>(
    mine && base ? quotaRoom(session.user!, base.limits) : { memory: Infinity, cpu: Infinity, disk: Infinity, diskOptional: true },
  )
  const free = $derived(node && base ? freeMemory(node) + base.limits.memory_mb : Infinity)
  const memoryHint = $derived.by(() => {
    if (!mayResize) return t('settings.limits.locked')
    if (node && Number.isFinite(free)) {
      return now!.limits.memory_mb > free ? t('settings.limits.over', { node: node.name }) : t('settings.limits.node', { node: node.name, free: fmt.megabytes(free) })
    }
    return Number.isFinite(room.memory) ? t('settings.limits.quota', { max: fmt.megabytes(room.memory) }) : undefined
  })

  const addressHint = $derived.by(() => {
    const guide = guideFor(template?.game ?? '')
    const port = now?.ports[template?.ports[0]?.name ?? ''] ?? 0
    if (now && portIsGuess(guide, now.public_address, port)) return t('settings.address.port', { port: String(port), usual: String(guide.usual) })
    return t(guide.id === 'bedrock' ? 'settings.address.bedrock' : 'settings.address.hint')
  })

  /** Everything {{…}} can stand for in the start command. */
  const values = $derived.by((): Record<string, string> => {
    if (!now || !detail) return {}
    const portOf = (name: string) => {
      const offset = detail.template.ports.find((p) => p.name === name)?.offset
      return offset ? now.ports[detail.template.ports[0]!.name]! + offset : (now.ports[name] ?? '')
    }
    const ports = detail.ports.map((p) => [`PORT_${p.name.toUpperCase().replace(/[^A-Z0-9]/g, '_')}`, String(portOf(p.name))])
    return {
      MEMORY_MB: String(now.limits.memory_mb),
      CPU_PERCENT: String(now.limits.cpu_percent),
      DISK_MB: String(now.limits.disk_mb),
      PORT: String(portOf(detail.ports[0]?.name ?? '')),
      ...Object.fromEntries(ports),
      SERVER_ID: detail.id,
      SERVER_NAME: now.name,
      BIND_IP: '0.0.0.0',
      ...Object.fromEntries(variables.map((v) => [v.key, v.type === 'secret' ? '••••••' : (now.variables[v.key] ?? '')])),
    }
  })
</script>

{#if !detail || !now || !template}
  <Skeleton height={220} count={3} gap={20} />
{:else}
  {#if pending.length}
    <div class="notice">
      <Notice icon={Hammer} tone="warn" title={t('settings.reinstall.needed', { names: pending.join(', ') })}>
        <p>{t('settings.reinstall.needed.body')}</p>
        {#snippet actions()}<Button icon={Hammer} onclick={() => (reinstalling = true)}>{t('settings.reinstall')}</Button>{/snippet}
      </Notice>
    </div>
  {:else if detail.restart_needed && live.up}
    <div class="notice">
      <Notice icon={RotateCw} tone="warn" title={t('notice.restart')}>
        <p>{t('notice.restart.body')}</p>
        {#snippet actions()}
          {#if live.can('power')}<Button icon={RotateCw} busy={live.asked === 'restart'} onclick={() => power(live, 'restart')}>{t('power.restart')}</Button>{/if}
        {/snippet}
      </Notice>
    </div>
  {/if}
  {#if !write}<p class="readonly">{t('settings.readonly')}</p>{/if}

  <form onsubmit={save} novalidate>
    <!-- Disables everything inside for people who may only look. -->
    <fieldset class="sheet" disabled={!write}>
      <Section title={t('settings.general')}>
        <div class="identity">
          <Emblem seed={now.emblem} color={detail.color} size={64} />
          <Field label={t('settings.name')} error={form.fields.name}>
            <TextInput bind:value={() => now.name, (name) => set({ name })} maxlength={64} autocomplete="off" />
          </Field>
          {#if write}
            <span class="pattern">
              <EmblemPicker bind:value={() => now.emblem, (emblem) => set({ emblem })} color={detail.color}>
                {#snippet trigger(props)}<Button {...props}>{t('settings.emblem')}</Button>{/snippet}
              </EmblemPicker>
            </span>
          {/if}
        </div>
        <Field label={t('settings.description')} hint={t('settings.description.hint')} error={form.fields.description}>
          <TextArea bind:value={() => now.description, (description) => set({ description })} rows={2} maxlength={1000} />
        </Field>
      </Section>

      <Section title={t('settings.resources')} text={t('settings.resources.text')}>
        <fieldset disabled={!mayResize}>
          <LimitsFields bind:limits={() => now.limits, (limits) => set({ limits })} {room} recommended={template.limits} errors={form.fields} {memoryHint} strict={!!patch.limits} />
        </fieldset>
      </Section>

      {#if variables.length}
        <Section title={t('settings.game')} text={t('settings.game.text')}>
          <div class="fields">
            {#each variables as variable (variable.key)}
              {const locked = $derived(variable.admin_only && !session.admin)}
              <div data-variable={variable.key}><VariableField
                {variable}
                bind:value={() => now.variables[variable.key] ?? '', (v) => setVariable(variable.key, v)}
                error={form.fields[`variables.${variable.key}`]}
                note={locked ? t('settings.variable.admin') : variable.reinstall ? t('settings.reinstall.note') : undefined}
                disabled={locked}
              /></div>
            {/each}
          </div>
        </Section>
      {/if}

      <Section title={t('settings.ports')} text={t('settings.ports.text', { node: detail.node_name })}>
        <PortFields ports={template.ports} bind:values={() => now.ports, setPorts} errors={form.fields} disabled={!write} />
        <div class="address" data-variable={PUBLIC_ADDRESS}>
          <Field label={t('settings.address')} note={t('settings.address.optional')} hint={addressHint} error={form.fields.public_address}>
            <TextInput bind:value={() => now.public_address, (public_address) => set({ public_address })} mono autocomplete="off" autocapitalize="off" spellcheck={false} placeholder="play.example.com:25565" />
          </Field>
        </div>
      </Section>

      <Section title={t('settings.behaviour')} text={t('settings.behaviour.text')}>
        <div class="checks">
          <Checkbox label={t('settings.auto_start')} hint={t('settings.auto_start.hint')} bind:checked={() => now.auto_start, (auto_start) => set({ auto_start })} />
          {#if detail.sleep_supported}
            <div class="sleep">
              <Checkbox label={t('settings.sleep')} hint={t('settings.sleep.hint')} bind:checked={() => now.sleep_minutes > 0, (on) => set({ sleep_minutes: on ? base?.sleep_minutes || 15 : 0 })} />
              {#if now.sleep_minutes > 0}
                <div class="after">
                  <Field label={t('settings.sleep.after')} error={form.fields.sleep_minutes}>
                    <NumberInput min={5} max={1440} step={5} unit={t('settings.sleep.minutes')} bind:value={() => now.sleep_minutes, (v) => set({ sleep_minutes: Math.max(1, v ?? 1) })} />
                  </Field>
                </div>
              {/if}
            </div>
          {/if}
          <Checkbox label={t('settings.crash_restart')} hint={t('settings.crash_restart.hint')} bind:checked={() => now.crash_restart, (crash_restart) => set({ crash_restart })} />
        </div>
      </Section>

      <Section title={t('settings.start')} text={t('settings.start.text')}>
        <StartCommand bind:value={() => now.start, (start) => set({ start })} fallback={detail.start_default} {values} error={form.fields.start} disabled={!write} />
      </Section>

      <Section title={t('settings.public')} text={t('settings.public.text')}>
        <PublicPage
          name={now.name}
          bind:value={() => now.public_status, (public_status) => set({ public_status })}
          saved={detail.public_status}
          error={form.fields['public_status.slug'] ?? form.fields.public_status}
          disabled={!write}
        />
      </Section>

      {#if session.admin && users.length}
        <Section title={t('settings.owner')} text={t('settings.owner.text')}>
          <div class="owner">
            <Field label={t('settings.owner')} error={form.fields.owner_id}>
              <Select bind:value={() => now.owner_id, (owner_id) => set({ owner_id })} options={users.map((u) => ({ value: u.id, label: `${u.username} (${u.email})` }))} />
            </Field>
          </div>
        </Section>
      {/if}
    </fieldset>
    <SaveBar {form} {dirty} disabled={!!patch.limits && Object.keys(limitProblems(patch.limits, room)).length > 0} text={summary} ondiscard={() => ((changes = {}), form.reset())} />
  </form>

  <Danger {server} onreinstall={() => (reinstalling = true)} onmove={() => (moving = true)} />
{/if}

{#if moving && detail}<TransferDialog {server} {detail} onclose={() => (moving = false)} />{/if}
{#if reinstalling && detail}<ReinstallDialog server={live} {detail} onclose={() => (reinstalling = false)} />{/if}

<style>
  .notice {
    margin-bottom: 16px;
  }
  .readonly {
    margin-bottom: 14px;
    color: var(--ink-2);
  }
  .sheet {
    border: 1px solid var(--line);
    border-radius: var(--r-panel);
    background: var(--surface);
  }
  fieldset {
    min-width: 0;
  }
  .identity {
    display: grid;
    grid-template-columns: 64px minmax(0, 1fr) auto;
    align-items: end;
    gap: 16px;
    margin-bottom: 18px;
  }
  .fields {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(240px, 100%), 1fr));
    align-items: start;
    gap: 18px 24px;
  }
  .checks {
    display: grid;
    gap: 10px;
  }
  .address {
    max-width: 480px;
    margin-top: 18px;
  }
  .owner {
    max-width: 360px;
  }
  .after {
    max-width: 200px;
    margin: 8px 0 6px 28px;
  }
  @media (max-width: 599px) {
    .identity {
      grid-template-columns: 64px minmax(0, 1fr);
    }
    .pattern {
      grid-column: 1 / -1;
      display: grid;
    }
  }
</style>
