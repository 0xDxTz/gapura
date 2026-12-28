<script lang="ts">
  import type { Quota } from '$lib/api'
  import { t } from '$lib/i18n'
  import Field from '$ui/Field.svelte'
  import NumberInput from '$ui/NumberInput.svelte'

  /** How much a person may create. Empty means unlimited, except where a number is counted: servers and databases. */
  let { quota = $bindable(), error }: { quota: Quota; error?: string } = $props()

  const set = (change: Partial<Quota>) => (quota = { ...quota, ...change })
  const scaled = (key: 'memory_mb' | 'cpu_percent' | 'disk_mb', unit: number) => ({
    get: () => (quota[key] ? Math.round((quota[key] / unit) * 100) / 100 : null),
    set: (v: number | null) => set({ [key]: Math.round((v ?? 0) * unit) }),
  })
  const memory = scaled('memory_mb', 1024)
  const cpu = scaled('cpu_percent', 100)
  const disk = scaled('disk_mb', 1024)
  const off = $derived(!quota.servers)
  const none = $derived(off ? '–' : t('limits.none'))
</script>

<div class="fields">
  <Field label={t('home.title')} hint={off ? t('users.quota.none') : undefined} {error}>
    <NumberInput min={0} step={1} bind:value={() => quota.servers, (v) => set({ servers: v ?? 0 })} />
  </Field>
  <Field label={t('stat.memory')}>
    <NumberInput unit="GB" min={0} step="any" placeholder={none} disabled={off} bind:value={memory.get, memory.set} />
  </Field>
  <Field label={t('limits.cpu')}>
    <NumberInput unit={t('limits.cores')} min={0} step="any" placeholder={none} disabled={off} bind:value={cpu.get, cpu.set} />
  </Field>
  <Field label={t('stat.disk')}>
    <NumberInput unit="GB" min={0} step="any" placeholder={none} disabled={off} bind:value={disk.get, disk.set} />
  </Field>
  <Field label={t('users.quota.databases')} hint={t('users.quota.databases.hint')}>
    <NumberInput min={0} step={1} bind:value={() => quota.databases, (v) => set({ databases: v ?? 0 })} />
  </Field>
</div>

<style>
  .fields {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 16px 20px;
  }
</style>
