<script lang="ts">
  import ScrollText from '@lucide/svelte/icons/scroll-text'
  import { api, ApiError, type CreateServerRequest, type Limits, type Node, type Template, type TemplateSummary, type User } from '$lib/api'
  import { Form } from '$lib/form.svelte'
  import { fmt, i18n, t } from '$lib/i18n'
  import { events } from '$lib/live/events.svelte'
  import { session } from '$lib/live/session.svelte'
  import { href, router } from '$lib/router/router.svelte'
  import { blank, choices } from '$lib/server/choices'
  import { freeDisk, freeMemory, limitProblems, nodeDisk, nodeMemory, quotaRoom, startLimits, type Room } from '$lib/server/limits'
  import LimitsFields from '$lib/server/LimitsFields.svelte'
  import PortFields from '$lib/server/PortFields.svelte'
  import QuotaMeter from '$lib/server/QuotaMeter.svelte'
  import { fits, fitsSome, systemNames } from '$lib/server/systems'
  import VariableField from '$lib/server/VariableField.svelte'
  import Button from '$ui/Button.svelte'
  import Checkbox from '$ui/Checkbox.svelte'
  import EmblemPicker, { newEmblem } from '$ui/EmblemPicker.svelte'
  import ErrorState from '$ui/ErrorState.svelte'
  import Field from '$ui/Field.svelte'
  import Fold from '$ui/Fold.svelte'
  import FormError from '$ui/FormError.svelte'
  import Linked from '$ui/Linked.svelte'
  import Select from '$ui/Select.svelte'
  import Skeleton from '$ui/Skeleton.svelte'
  import TextInput from '$ui/TextInput.svelte'
  import { onDestroy, onMount, tick } from 'svelte'
  import Nameplate from './Nameplate.svelte'
  import NodeChoice from './NodeChoice.svelte'
  import { WorldChoice } from './world.svelte'
  import WorldRun from './WorldRun.svelte'
  import WorldSection from './WorldSection.svelte'

  let { template: summary, name = $bindable() }: { template: TemplateSummary; name: string } = $props()

  let template = $state.raw<Template | null>(null)
  let nodes = $state.raw<Node[]>([])
  let users = $state.raw<User[]>([])
  let error = $state('')

  let emblem = $state(newEmblem())
  let values = $state<Record<string, string>>({})
  let limits = $state.raw<Limits>({ memory_mb: 0, cpu_percent: 0, disk_mb: 0 })
  let nodeId = $state('')
  let ownerId = $state(session.user!.id)
  let description = $state('')
  let ports = $state<Record<string, number | null>>({})
  let startAfter = $state(true)
  let moreOpen = $state(false)
  let resourcesOpen = $state(false)
  let advancedOpen = $state(false)

  const form = new Form()
  const id = $props.id()

  const world = new WorldChoice((server) => void router.go(href('server.console', { id: server })))
  onDestroy(() => world.leave())
  /** What the world decides, so nobody is asked. */
  const DECIDED = ['VERSION', 'JAVA_VERSION']
  /** What a server takes on the disk besides its world, as in internal/panel/worlds. */
  const SERVER_MB = 512
  let packs = $state(false)
  let loader = $state(false)
  // Each upload is agreed to anew. Its two settings are a proposal: what people choose themselves counts.
  const RULES = { DIFFICULTY: 'difficulty', GAMEMODE: 'game_mode' } as const
  const ofWorld = (key: string) => world.preview?.[RULES[key as keyof typeof RULES]]
  let shown = ''
  $effect(() => {
    const revision = world.preview ? world.is!.revision! : ''
    if (!template || revision === shown) return
    shown = revision
    packs = loader = false
    for (const key of Object.keys(RULES)) values[key] = ofWorld(key) ?? template.variables.find((v) => v.key === key)?.default ?? ''
  })
  const unfitWorld = $derived(!!world.preview?.targets.find((x) => x.template_id === summary.id)?.problem)
  // A large world needs more than the recommendation, which has to leave room to build as well.
  $effect(() => {
    if (!world.preview || !template || !limits.disk_mb) return
    const size = world.preview.targets.find((x) => x.template_id === summary.id)?.size_bytes ?? 0
    const wanted = Math.ceil((size / 2 ** 20 + SERVER_MB) * 1.5)
    if (limits.disk_mb < wanted && limits.disk_mb < room.disk) limits = { ...limits, disk_mb: Math.min(wanted, room.disk) }
  })
  let element = $state<HTMLFormElement>()

  // Admins get the whole record, with disk space and capacity; others only what they need to choose.
  const loadNodes = async () => (nodes = await (session.admin ? api.nodes.list() : api.placements()))

  async function load() {
    try {
      const [got] = await Promise.all([api.templates.get(summary.id), loadNodes()])
      values = Object.fromEntries(got.variables.map((v) => [v.key, v.default ?? '']))
      ports = Object.fromEntries(got.ports.map((p) => [p.name, null]))
      limits = startLimits(got.limits, session.user!, room)
      template = got
      error = ''
    } catch (e) {
      error = e instanceof ApiError ? e.message : t('error.internal')
    }
  }
  void load()
  onMount(() => {
    if (summary.worlds) void world.load()
  })
  $effect(() => {
    if (!session.admin) return
    void api.users.list().then((list) => (users = list), () => {}) // without it the server is simply yours
  })
  $effect(() =>
    events.on((frame) => {
      if (frame.type === 'node' && nodes.some((n) => n.id === frame.node_id && n.online !== frame.online && frame.online !== undefined)) void loadNodes()
    }),
  )

  const online = $derived(nodes.filter((n) => n.online && fits(summary.systems, n)))
  /** Somebody followed a link to a game that none of the machines can run. */
  const unfit = $derived(!fitsSome(summary.systems, nodes))
  /** Where "automatic" puts it: the panel picks the node with the most free memory. */
  const automatic = $derived(online.toSorted((a, b) => freeMemory(b) - freeMemory(a))[0])
  const node = $derived(nodes.find((n) => n.id === nodeId) ?? automatic)

  const room = $derived.by((): Room => {
    const quota = quotaRoom(session.user!)
    if (!node) return { ...quota, diskOptional: quota.disk === Infinity }
    // An admin who names a node may promise more than it has; nobody else can.
    const free = session.admin && nodeId ? [nodeMemory(node) || Infinity, nodeDisk(node) || Infinity] : [freeMemory(node), freeDisk(node)]
    return { memory: Math.min(quota.memory, free[0]!), cpu: quota.cpu, disk: Math.min(quota.disk, free[1]!), diskOptional: quota.disk === Infinity }
  })
  /** Asking anyway would only end in a refusal. */
  const blocked = $derived(!!template && online.length > 0 && Object.keys(limitProblems(limits, room)).length > 0)
  const overbooked = $derived(!!node && !!nodeId && limits.memory_mb > freeMemory(node))
  const tight = $derived(!!template && limits.memory_mb > 0 && limits.memory_mb < template.limits.memory_mb)

  const memoryHint = $derived.by(() => {
    if (!template) return undefined
    if (room.memory < 64) return t('create.memory.full')
    if (overbooked) return t('create.memory.over', { node: node!.name, free: fmt.megabytes(freeMemory(node!)) })
    const wanted = fmt.megabytes(template.limits.memory_mb)
    if (tight) return t('create.memory.tight', { name: template.name, wanted })
    return t('create.memory.hint', { wanted, max: fmt.megabytes(room.memory) })
  })

  /** A ticked box the template insists on is an agreement, not a setting: it stands at the top. */
  const consents = $derived(template?.variables.filter((v) => v.type === 'bool' && v.required) ?? [])
  const settings = $derived(template?.variables.filter((v) => !consents.includes(v) && (session.admin || !v.admin_only) && !(world.preview && DECIDED.includes(v.key))) ?? [])
  const asked = $derived(choices(settings))
  // Folded away as long as the recommendation fits; otherwise there is something to decide.
  $effect(() => {
    if (blocked || tight) resourcesOpen = true
  })
  const resources = $derived(
    limits.disk_mb
      ? t('create.resources.text', { memory: fmt.megabytes(limits.memory_mb), disk: fmt.megabytes(limits.disk_mb) })
      : t('create.resources.text.free', { memory: fmt.megabytes(limits.memory_mb) }),
  )

  const names = (list: { name: string }[]) => list.map((x) => i18n.game(x.name)).join(', ')

  async function create() {
    const ok = await form.run(async () => {
      const wishes = Object.entries(ports).filter((p): p is [string, number] => p[1] !== null)
      const request: CreateServerRequest = {
        name,
        emblem,
        description,
        template_id: summary.id,
        node_id: nodeId || undefined,
        owner_id: ownerId === session.user!.id ? undefined : ownerId,
        limits,
        // Nobody but an admin may even mention an admin-only variable.
        variables: Object.fromEntries([...consents, ...settings].map((v) => [v.key, values[v.key]!])),
        ports: Object.fromEntries(wishes),
        start_after_install: startAfter,
      }
      if (world.preview) {
        await world.bring({ server: request, accept_data_packs: packs, accept_loader: loader })
        if (world.changed) element?.querySelector('#world-title')?.scrollIntoView({ block: 'start' })
        return
      }
      const made = await api.servers.create(request)
      await router.go(href('server.console', { id: made.id }))
    })
    if (ok) return
    const wrong = Object.keys(form.fields)
    if (asked.rest.some((v) => wrong.includes(`variables.${v.key}`))) moreOpen = true
    if (wrong.some((f) => f.startsWith('limits.'))) resourcesOpen = true
    if (wrong.some((f) => /^(node_id|owner_id|description|ports\.)/.test(f))) advancedOpen = true
    await tick()
    const field = element?.querySelector<HTMLElement>('[aria-invalid="true"]')
    field?.focus({ preventScroll: true })
    field?.scrollIntoView({ block: 'center' })
  }
</script>

<form {id} bind:this={element} onsubmit={(e) => (e.preventDefault(), void create())} novalidate>
  <Nameplate {summary} {emblem} bind:name error={form.fields.name}>
    <EmblemPicker bind:value={emblem} color={summary.color}>
      {#snippet trigger(props)}<Button {...props}>{t('create.pattern')}</Button>{/snippet}
    </EmblemPicker>
  </Nameplate>

  {#if world.running}
    <WorldRun {world} />
  {:else if error}
    <ErrorState message={error} retry={load} />
  {:else if !template}
    <Skeleton height={180} count={3} gap={16} />
  {:else}
    <div class="split">
      <div class="sheet">
        {#if summary.worlds && world.is}
          <WorldSection {world} template={summary.id} accounts={values.ONLINE_MODE !== 'false'} bind:packs bind:loader errors={form.fields} />
        {/if}
        {#if template.notices?.length || consents.length}
          <section class="terms">
            <h2><ScrollText size={18} strokeWidth={1.9} />{t('create.notices')}</h2>
            {#each template.notices ?? [] as notice (notice)}<p><Linked text={i18n.game(notice)} /></p>{/each}
            {#each consents as variable (variable.key)}
              <VariableField {variable} bind:value={values[variable.key]!} error={form.fields[`variables.${variable.key}`]} />
            {/each}
          </section>
        {/if}

        {#if settings.length}
          <section>
            <h2>{t('create.settings')}</h2>
            {#if asked.first.length}
              <div class="fields">
                {#each asked.first as variable (variable.key)}
                  <VariableField {variable} note={blank(variable) ? t('create.required') : values[variable.key] && ofWorld(variable.key) === values[variable.key] ? t('world.settings.field') : undefined} bind:value={values[variable.key]!} error={form.fields[`variables.${variable.key}`]} />
                {/each}
              </div>
            {/if}
            {#if asked.rest.length}
              <div class={{ fold: asked.first.length }}>
                <Fold title={t('create.more', { n: asked.rest.length })} text={names(asked.rest)} bind:open={moreOpen}>
                  <div class="fields">
                    {#each asked.rest as variable (variable.key)}
                      <VariableField {variable} bind:value={values[variable.key]!} error={form.fields[`variables.${variable.key}`]} />
                    {/each}
                  </div>
                </Fold>
              </div>
            {/if}
          </section>
        {/if}

        <section>
          <Fold title={t('create.resources')} text={resources} bind:open={resourcesOpen}>
            <LimitsFields bind:limits {room} recommended={template.limits} errors={form.fields} {memoryHint} strict={online.length > 0} />
          </Fold>
        </section>

        <section>
          <Fold title={t('create.advanced')} text={t(session.admin ? 'create.advanced.admin' : 'create.advanced.text')} bind:open={advancedOpen}>
            <div class="stack">
              {#if nodes.length > 1}<NodeChoice {nodes} systems={summary.systems} {automatic} bind:value={nodeId} error={form.fields.node_id} />{/if}
              <Checkbox bind:checked={startAfter} label={t('create.start')} hint={t('create.start.hint')} />
              <fieldset>
                <legend>{t('create.ports')}</legend>
                <p class="hint">{t('create.ports.text')}</p>
                <PortFields ports={template.ports} bind:values={ports} errors={form.fields} />
              </fieldset>
              <div class="fields">
                {#if users.length > 1}
                  <Field label={t('create.owner')} error={form.fields.owner_id}>
                    <Select bind:value={ownerId} options={users.map((u) => ({ value: u.id, label: u.username }))} />
                  </Field>
                {/if}
                <Field label={t('create.description')} error={form.fields.description}>
                  <TextInput bind:value={description} maxlength={1000} placeholder={t('create.description.hint')} />
                </Field>
              </div>
            </div>
          </Fold>
        </section>
      </div>

      <div class="side">
        <div class="about">
          <p>{i18n.game(template.description)}</p>
          {#if !summary.verified}<p>{t('template.unverified.text')}</p>{/if}
          {#if nodes.length > 1 && online.length && node}<p>{t('create.goes', { node: node.name })}</p>{/if}
        </div>
        {#if !session.admin}
          <div class="quota">
            <h2>{t('create.quota')}</h2>
            <QuotaMeter quota={session.user!.quota} usage={session.user!.usage} adding={{ servers: 1, databases: 0, ...limits }} />
          </div>
        {/if}
        <div class="go">
          {#if unfit}<FormError message={t('create.needs', { systems: systemNames(summary.systems) })} />
          {:else if !online.length}<FormError message={t(session.admin ? 'create.no_node.admin' : 'create.no_node')} />{/if}
          <FormError message={form.message || (blocked || Object.keys(form.fields).length ? t('create.check') : '')} />
          <Button type="submit" variant="primary" wide busy={form.busy} disabled={!online.length || blocked || world.uploading || unfitWorld}>{t('home.create')}</Button>
        </div>
      </div>
    </div>
  {/if}
</form>

<style>
  .split {
    display: grid;
    grid-template-columns: minmax(0, 1fr) 264px;
    align-items: start;
    gap: 48px;
  }
  .sheet {
    border: 1px solid var(--line);
    border-radius: var(--r-panel);
    background: var(--surface);
  }
  section {
    padding: 22px 24px 26px;
  }
  .sheet > :global(section + section) {
    border-top: 1px solid var(--line);
  }
  h2 {
    margin-bottom: 16px;
    font-size: var(--t-16);
    font-weight: 650;
  }
  .terms {
    display: grid;
    gap: 8px;
  }
  .terms h2 {
    display: flex;
    align-items: center;
    gap: 9px;
    margin-bottom: 0;
  }
  .terms h2 :global(svg) {
    color: var(--ink-3);
  }
  .terms p {
    max-width: 70ch;
    color: var(--ink-2);
  }
  .fields {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(240px, 100%), 1fr));
    align-items: start;
    gap: 18px 24px;
  }
  .fold {
    margin-top: 22px;
  }
  .stack {
    display: grid;
    gap: 26px;
  }
  legend {
    padding: 0;
    font-weight: 600;
  }
  .hint {
    margin-bottom: 14px;
    font-size: var(--t-13);
    color: var(--ink-2);
  }
  .side {
    position: sticky;
    top: 28px;
    display: grid;
    gap: 14px;
  }
  .about {
    display: grid;
    gap: 8px;
    color: var(--ink-2);
  }
  .quota {
    padding: 16px 0;
    border-block: 1px solid var(--line);
  }
  .quota h2 {
    margin-bottom: 12px;
    font-size: var(--t-14);
  }
  .go {
    display: grid;
    gap: 10px;
  }
  @media (max-width: 999px) {
    /* What has the focus must not hide behind the button at the bottom. */
    form :global(:is(input, select, summary, button)) {
      scroll-margin-block: 72px 96px;
    }
    .split {
      grid-template-columns: minmax(0, 1fr);
      gap: 24px;
    }
    .side {
      position: static;
    }
    /* The button stays under the thumb however long the form is. */
    .go {
      position: sticky;
      bottom: 0;
      z-index: 2;
      margin: 0 calc(var(--gutter) * -1);
      padding: 12px var(--gutter) calc(12px + env(safe-area-inset-bottom));
      border-top: 1px solid var(--line);
      background: var(--bg);
    }
    /* Sticks within the form, not only within its own column. */
    .side {
      display: contents;
    }
    .about {
      order: -1;
    }
  }
  @media (max-width: 599px) {
    section {
      padding: 18px 16px 22px;
    }
  }
</style>
