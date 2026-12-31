<script lang="ts">
  import Bell from '@lucide/svelte/icons/bell'
  import CloudOff from '@lucide/svelte/icons/cloud-off'
  import Copy2 from '@lucide/svelte/icons/copy'
  import Download from '@lucide/svelte/icons/download'
  import Ellipsis from '@lucide/svelte/icons/ellipsis'
  import Pencil from '@lucide/svelte/icons/pencil'
  import Plus from '@lucide/svelte/icons/plus'
  import Trash2 from '@lucide/svelte/icons/trash-2'
  import TriangleAlert from '@lucide/svelte/icons/triangle-alert'
  import { ApiError, type Phase } from '$lib/api'
  import { confirm } from '$lib/confirm.svelte'
  import { MOTIFS } from '$lib/emblem'
  import { theme } from '$lib/theme.svelte'
  import { toasts } from '$lib/toasts.svelte'
  import Button from '$ui/Button.svelte'
  import Checkbox from '$ui/Checkbox.svelte'
  import Copy from '$ui/Copy.svelte'
  import Dialog from '$ui/Dialog.svelte'
  import Emblem from '$ui/Emblem.svelte'
  import EmptyState from '$ui/EmptyState.svelte'
  import ErrorState from '$ui/ErrorState.svelte'
  import Field from '$ui/Field.svelte'
  import FormError from '$ui/FormError.svelte'
  import IconButton from '$ui/IconButton.svelte'
  import Menu from '$ui/Menu.svelte'
  import Meter from '$ui/Meter.svelte'
  import Notice from '$ui/Notice.svelte'
  import NumberInput from '$ui/NumberInput.svelte'
  import PageHeader from '$ui/PageHeader.svelte'
  import Panel from '$ui/Panel.svelte'
  import PasswordInput from '$ui/PasswordInput.svelte'
  import Rows from '$ui/Rows.svelte'
  import Choices from '$ui/Choices.svelte'
  import Segmented from '$ui/Segmented.svelte'
  import Select from '$ui/Select.svelte'
  import Skeleton from '$ui/Skeleton.svelte'
  import Sparkline from '$ui/Sparkline.svelte'
  import StateBadge from '$ui/StateBadge.svelte'
  import Switch from '$ui/Switch.svelte'
  import Table from '$ui/Table.svelte'
  import Tabs from '$ui/Tabs.svelte'
  import TextArea from '$ui/TextArea.svelte'
  import TextInput from '$ui/TextInput.svelte'
  import Time from '$ui/Time.svelte'
  import UserLabel from '$ui/UserLabel.svelte'

  // Development only: every component in its states. English on purpose.
  let name = $state('Survival')
  let password = $state('correct horse')
  let memory = $state<number | null>(4096)
  let version = $state<'latest' | '1.21.11' | '1.20.6'>('latest')
  let notes = $state('')
  let checked = $state(true)
  let unchecked = $state(false)
  let on = $state(true)
  let off = $state(false)
  let view = $state<'list' | 'grid' | 'tree'>('list')
  let files = $state<'keep' | 'wipe'>('keep')
  let dialog = $state(false)

  const phases: Phase[] = ['running', 'starting', 'stopping', 'installing', 'restoring', 'offline', 'closed', 'crashed', 'install_failed', 'unknown', 'suspended']
  const wave = Array.from({ length: 60 }, (_, i) => 40 + 24 * Math.sin(i / 5) + 10 * Math.sin(i / 1.7))
  const tints = ['#4f9d5b', '#c4492d', '#4a78b8', '#dc9a2e', '#7a5cc0', '#2f9fc0', '#8a9a90', '#b8324a']
  const people = [
    { id: '1', name: 'raka', email: 'raka@example.com', role: 'admin', servers: 12, seen: new Date(Date.now() - 4e5).toISOString() },
    { id: '2', name: 'sekar', email: 'sekar@example.com', role: 'user', servers: 2, seen: new Date(Date.now() - 9e7).toISOString() },
  ]
</script>

<main class="kit">
  <PageHeader title="Kit" text="Every component, in its states. Only in development builds." back={{ href: '/', label: 'Servers' }}>
    {#snippet actions()}
      <Segmented
        label="Theme"
        bind:value={() => theme.choice, (v) => theme.set(v)}
        options={[{ value: 'system', label: 'System' }, { value: 'light', label: 'Light' }, { value: 'dark', label: 'Dark' }]}
      />
    {/snippet}
  </PageHeader>

  <h2>Emblem</h2>
  <div class="emblems">
    {#each MOTIFS as motif, m (motif)}
      <div class="motif">
        <b>{motif}</b>
        <div class="row">
          {#each [0, 1, 2, 3, 4, 5, 6, 7] as i (i)}
            <Emblem seed="" color={tints[(i + m) % 8]!} spec={{ motif, scheme: i % 4, cut: i > 3 ? 1 : 0, flip: i % 2 === 1 }} />
          {/each}
        </div>
        <div class="band"><Emblem kind="band" seed="" color={tints[m]!} spec={{ motif, scheme: 0, cut: m % 2, flip: false }} /></div>
      </div>
    {/each}
  </div>

  <h2>Buttons</h2>
  <div class="row">
    <Button variant="primary" icon={Plus}>Create server</Button>
    <Button icon={Download}>Download</Button>
    <Button>Plain</Button>
    <Button variant="quiet">Quiet</Button>
    <Button variant="danger" icon={Trash2}>Delete</Button>
    <Button variant="danger-fill">Delete server</Button>
    <Button variant="primary" busy>Saving</Button>
    <Button disabled>Disabled</Button>
    <Button size="small">Small</Button>
    <IconButton icon={Pencil} label="Rename" />
    <IconButton icon={Bell} label="Notify" pressed />
    <IconButton icon={Copy2} label="Copy" variant="plain" />
    <IconButton icon={Trash2} label="Delete" tone="bad" />
    <Menu
      items={[
        { label: 'Rename', icon: Pencil, hint: 'F2', run: () => toasts.ok('Renamed') },
        { label: 'Download', icon: Download },
        { label: 'Not now', disabled: true },
        'line',
        { label: 'Sort by name', checked: true },
        'line',
        { label: 'Delete', icon: Trash2, danger: true },
      ]}
      align="start"
    >
      {#snippet trigger(props)}<IconButton {...props} icon={Ellipsis} variant="plain" label="More" />{/snippet}
    </Menu>
  </div>

  <h2>States</h2>
  <div class="row wide">{#each phases as phase (phase)}<StateBadge {phase} />{/each}</div>

  <h2>Forms</h2>
  <Panel title="Server" text="Fields tie label, hint and error to the control inside them.">
    <div class="form">
      <Field label="Name"><TextInput bind:value={name} /></Field>
      <Field label="Address" note="Optional" error="This port is taken by Midgard."><TextInput value="play.example:25565" mono /></Field>
      <Field label="Password"><PasswordInput bind:value={password} autocomplete="new-password" /></Field>
      <Field label="Memory" hint="Leave some for the system."><NumberInput bind:value={memory} unit="MB" min={128} step={128} /></Field>
      <Field label="Version">
        <Select bind:value={version} options={[{ value: 'latest', label: 'Latest' }, { value: '1.21.11', label: '1.21.11' }, { value: '1.20.6', label: '1.20.6' }]} />
      </Field>
      <Field label="Locked"><TextInput value="Only an admin can change this" disabled /></Field>
      <Field label="Notes"><TextArea bind:value={notes} placeholder="Anything your friends should know" /></Field>
      <div>
        <Checkbox bind:checked label="Start after installing" hint="The first start can take a while." />
        <Checkbox bind:checked={unchecked} label="Delete all files first" />
        <Checkbox checked={false} indeterminate label="Some selected" />
        <Checkbox checked disabled label="Read console" />
      </div>
      <div>
        <Switch bind:checked={on} label="Restart after a crash" hint="Pauses after three crashes in ten minutes." />
        <Switch bind:checked={off} label="Start with the node" />
      </div>
      <Segmented label="View" bind:value={view} options={[{ value: 'list', label: 'List', count: 12 }, { value: 'grid', label: 'Grid' }, { value: 'tree', label: 'Tree' }]} />
      <Choices
        label="Files"
        bind:value={files}
        options={[
          { value: 'keep', label: 'Keep newer files', hint: 'Files from the backup replace what is there.' },
          { value: 'wipe', label: 'Delete everything first', hint: 'Everything added since then is lost.', danger: true },
        ]}
      />
    </div>
    <div class="gap"><FormError message="The node has only 2 GB of memory left. Choose less, or another node." /></div>
    {#snippet footer()}<Button>Cancel</Button><Button variant="primary">Save changes</Button>{/snippet}
  </Panel>

  <h2>Dialogs and toasts</h2>
  <div class="row">
    <Button onclick={() => (dialog = true)}>Dialog</Button>
    <Button onclick={() => confirm({ title: 'Restore “Nightly”?', body: 'Current files are replaced by those of the backup.', action: 'Restore' })}>Confirm</Button>
    <Button
      variant="danger"
      onclick={() =>
        confirm({
          title: 'Delete Survival?',
          body: 'All files, backups and schedules of this server are deleted. This cannot be undone.',
          action: 'Delete server',
          danger: true,
          type: 'Survival',
          run: async () => {
            await new Promise((done) => setTimeout(done, 900))
            throw new ApiError(503, 'node_offline', 'Node “jakarta-1” is not connected.')
          },
        })}>Type to confirm</Button
    >
    <Button onclick={() => toasts.ok('Backup restored')}>Toast</Button>
    <Button onclick={() => toasts.ok('File deleted', { label: 'Undo', run: () => toasts.ok('File restored') })}>Toast with action</Button>
    <Button onclick={() => toasts.error('Node “basement” is not connected.')}>Error toast</Button>
  </div>
  <Dialog bind:open={dialog} title="Create backup">
    <Field label="Name"><TextInput value="Before the update" autofocus /></Field>
    {#snippet actions()}
      <Button onclick={() => (dialog = false)}>Cancel</Button>
      <Button variant="primary" onclick={() => (dialog = false)}>Create backup</Button>
    {/snippet}
  </Dialog>

  <h2>Navigation</h2>
  <Tabs
    label="Example"
    tabs={['Console', 'Files', 'Backups', 'Schedules', 'Members', 'Settings', 'Activity'].map((label, i) => ({ href: `#${label}`, label, current: i === 1, badge: i === 2 ? 3 : undefined }))}
  />

  <h2>Table and rows</h2>
  <Table
    label="People"
    columns={[
      { key: 'name', label: 'Name' },
      { key: 'servers', label: 'Servers', align: 'end', width: '120px' },
      { key: 'seen', label: 'Last seen', width: '200px' },
    ]}
    rows={people}
    rowKey={(p) => p.id}
    href={() => '#row'}
  >
    {#snippet cell(person, column)}
      {#if column === 'name'}<UserLabel name={person.name} email={person.email} role={person.role} />
      {:else if column === 'servers'}{person.servers}
      {:else}<Time at={person.seen} />{/if}
    {/snippet}
    {#snippet actions()}<IconButton icon={Ellipsis} label="More" />{/snippet}
  </Table>
  <div class="gap">
    <Rows rows={['Nightly', 'Before the update']} rowKey={(r) => r}>
      {#snippet row(r)}<div class="line"><b>{r}</b><Copy value="play.gapura.example:25565" /></div>{/snippet}
    </Rows>
  </div>

  <h2>Figures</h2>
  <div class="form">
    <Sparkline values={wave} max={100} height={36} />
    <Sparkline values={wave.slice(0, 12)} max={100} height={36} />
    <div class="meters">
      <Meter label="Disk" value={30} max={100} /><Meter label="Disk" value={84} max={100} /><Meter label="Disk" value={98} max={100} />
    </div>
    <Copy block value="curl -fsSL https://panel.example/install.sh | sh -s -- node --panel https://panel.example --token gpn_4f…" />
  </div>

  <h2>Conditions</h2>
  <div class="stack">
    <Notice icon={TriangleAlert} tone="bad" title="The server stopped on its own"><p>The last lines below usually say why.</p></Notice>
    <Notice icon={TriangleAlert} tone="warn" title="Restart to apply changed settings">{#snippet actions()}<Button>Restart</Button>{/snippet}</Notice>
    <Notice icon={CloudOff} title="No connection to basement"><p>The server is probably still running.</p></Notice>
    <EmptyState text="No backups yet. Make one before you change something big."><Button variant="primary" icon={Plus}>Create backup</Button></EmptyState>
    <ErrorState message="The panel does not answer. Check your connection." retry={() => new Promise((done) => setTimeout(done, 800))} />
    <Skeleton height={56} count={3} gap={8} />
  </div>
</main>

<style>
  .kit {
    max-width: 1080px;
    margin: 0 auto;
    padding: 40px var(--gutter) 120px;
  }
  h2 {
    margin: 48px 0 16px;
    font-size: var(--t-20);
    font-weight: 650;
    letter-spacing: -0.01em;
  }
  .row {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 10px;
  }
  .wide {
    gap: 14px 28px;
  }
  .emblems {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(min(100%, 480px), 1fr));
    gap: 24px;
  }
  .motif {
    display: grid;
    gap: 10px;
  }
  .motif b {
    text-transform: capitalize;
  }
  .band {
    height: 110px;
    border-radius: var(--r-panel);
    overflow: hidden;
  }
  .form {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(min(100%, 320px), 1fr));
    gap: 20px 28px;
    align-items: start;
  }
  .meters,
  .stack {
    display: grid;
    gap: 14px;
  }
  .gap {
    margin-top: 20px;
  }
  .line {
    display: flex;
    justify-content: space-between;
    gap: 16px;
    padding: 14px 16px;
  }
</style>
