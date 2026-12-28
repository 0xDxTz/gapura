<script lang="ts">
  import CloudCheck from '@lucide/svelte/icons/cloud-check'
  import Plug from '@lucide/svelte/icons/plug-zap'
  import { api, ApiError, type BackupStorage } from '$lib/api'
  import { confirm } from '$lib/confirm.svelte'
  import { Form } from '$lib/form.svelte'
  import { t } from '$lib/i18n'
  import { toasts } from '$lib/toasts.svelte'
  import Button from '$ui/Button.svelte'
  import Checkbox from '$ui/Checkbox.svelte'
  import ErrorState from '$ui/ErrorState.svelte'
  import Field from '$ui/Field.svelte'
  import Fold from '$ui/Fold.svelte'
  import FormError from '$ui/FormError.svelte'
  import Panel from '$ui/Panel.svelte'
  import PasswordInput from '$ui/PasswordInput.svelte'
  import Segmented from '$ui/Segmented.svelte'
  import Skeleton from '$ui/Skeleton.svelte'
  import TextInput from '$ui/TextInput.svelte'
  import Head from './settings/Head.svelte'
  import { addressOf, ORDER, PROVIDERS, recognise, type Provider } from './settings/providers'

  let saved = $state.raw<BackupStorage | null>(null)
  let error = $state('')

  let provider = $state<Provider>('aws')
  let part = $state('')
  let endpoint = $state('')
  let region = $state('')
  let pathStyle = $state(false)
  let bucket = $state('')
  let prefix = $state('')
  let accessKey = $state('')
  let secretKey = $state('')
  let isDefault = $state(true)
  let more = $state(false)

  function show(storage: BackupStorage) {
    saved = storage
    ;({ provider, part } = recognise(storage))
    ;({ endpoint, region, bucket, prefix } = storage)
    pathStyle = storage.configured ? storage.path_style : PROVIDERS[provider].pathStyle
    accessKey = storage.access_key
    secretKey = ''
    // Whoever sets this up wants backups to go there.
    isDefault = storage.configured ? storage.default : true
    more = !!prefix
  }
  async function load() {
    try {
      show(await api.storage.get())
      error = ''
    } catch (e) {
      error = e instanceof ApiError ? e.message : t('error.internal')
    }
  }
  void load()

  const preset = $derived(PROVIDERS[provider])
  const address = $derived(addressOf(provider, part, endpoint, region))
  const request = () => ({
    ...address, bucket, prefix, path_style: pathStyle, access_key: accessKey, secret_key: secretKey || undefined, default: isDefault,
  })

  const form = new Form()
  const testing = new Form()
  // One set of messages under the fields, whichever button was pressed last.
  const fields = $derived({ ...testing.fields, ...form.fields })
  const message = $derived(form.message || testing.message)

  const save = form.submit(async () => {
    testing.reset()
    show(await api.storage.save(request()))
    toasts.ok(t('storage.saved'))
  })
  const test = testing.submit(async () => {
    form.reset()
    await api.storage.test(request())
    toasts.ok(t('storage.tested'))
  })
  async function remove() {
    const yes = await confirm({
      title: t('storage.remove.title', { bucket: saved!.bucket }),
      body: t('storage.remove.text'),
      action: t('storage.remove'),
      danger: true,
      run: () => api.storage.remove(),
    })
    if (!yes) return
    toasts.ok(t('storage.removed'))
    void load()
  }
</script>

<Head />

{#if !saved}
  {#if error}<ErrorState message={error} retry={load} />{:else}<Skeleton height={420} />{/if}
{:else}
  <div class="split">
    <form novalidate onsubmit={save}>
      <Panel title={t('storage.title')} text={t('storage.text')}>
        <div class="stack">
          <div class="group">
            <b>{t('storage.provider')}</b>
            <Segmented
              label={t('storage.provider')}
              bind:value={provider}
              onchange={(next) => (pathStyle = PROVIDERS[next].pathStyle)}
              options={ORDER.map((value) => ({ value, label: PROVIDERS[value].name || t('storage.other') }))}
            />
          </div>

          {#if preset.part}
            <Field
              label={t(preset.part === 'region' ? 'storage.region' : 'storage.account')}
              hint={address.endpoint || t(preset.part === 'region' ? 'storage.region.hint' : 'storage.account.hint')}
              error={fields.endpoint ?? fields.region}
            >
              <TextInput bind:value={part} mono autocomplete="off" autocapitalize="off" spellcheck={false} placeholder={preset.example} />
            </Field>
          {:else}
            <Field label={t('webhooks.url')} error={fields.endpoint}>
              <TextInput bind:value={endpoint} mono type="url" autocomplete="off" spellcheck={false} placeholder={preset.example} />
            </Field>
          {/if}

          <Field label={t('storage.bucket')} hint={t('storage.bucket.hint')} error={fields.bucket}>
            <TextInput bind:value={bucket} mono autocomplete="off" autocapitalize="off" spellcheck={false} />
          </Field>
          <div class="pair">
            <Field label={t('storage.access')} error={fields.access_key}>
              <TextInput bind:value={accessKey} mono autocomplete="off" autocapitalize="off" spellcheck={false} />
            </Field>
            <Field label={t('storage.secret')} hint={saved.configured ? t('storage.secret.kept') : undefined} error={fields.secret_key}>
              <PasswordInput bind:value={secretKey} autocomplete="off" placeholder={saved.configured ? '••••••••••••' : ''} />
            </Field>
          </div>

          <Checkbox bind:checked={isDefault} label={t('storage.default')} hint={t('storage.default.hint')} />

          <Fold title={t('storage.more')} text={t('storage.more.text')} bind:open={() => more || !!fields.prefix || !!fields.path_style, (v) => (more = v)}>
            <div class="stack">
              <div class="pair">
                <Field label={t('storage.prefix')} hint={t('storage.prefix.hint')} error={fields.prefix}>
                  <TextInput bind:value={prefix} mono autocomplete="off" autocapitalize="off" spellcheck={false} placeholder="gapura" />
                </Field>
                {#if !preset.part}
                  <Field label={t('storage.region')} note={t('account.ssh.name.note')} error={fields.region}>
                    <TextInput bind:value={region} mono autocomplete="off" autocapitalize="off" spellcheck={false} placeholder={preset.region ?? 'us-east-1'} />
                  </Field>
                {/if}
              </div>
              <Checkbox bind:checked={pathStyle} label={t('storage.path_style')} hint={t('storage.path_style.hint')} />
              {#if fields.path_style}<p class="error" role="alert">{fields.path_style}</p>{/if}
            </div>
          </Fold>
          <FormError {message} />
        </div>
        {#snippet footer()}
          <Button icon={Plug} busy={testing.busy} disabled={form.busy} onclick={test}>{t('storage.test')}</Button>
          <Button type="submit" variant="primary" busy={form.busy} disabled={testing.busy}>{t(saved?.configured ? 'account.save' : 'storage.save')}</Button>
        {/snippet}
      </Panel>
    </form>

    <div class="side">
      {#if saved.configured}
        <div class="state">
          <p class="on"><CloudCheck size={18} />{t('storage.on')}</p>
          <p><span class="mono">{saved.bucket}</span> · {saved.endpoint.replace(/^https?:\/\//, '')}</p>
          <p>{t(saved.default ? 'storage.on.default' : 'storage.on.manual')}</p>
          <Button variant="danger" size="small" onclick={remove}>{t('storage.remove')}</Button>
        </div>
      {/if}
      <h2>{t('storage.how')}</h2>
      <ol>
        <li>{t('storage.how.bucket')}</li>
        <li>
          {t('storage.how.keys')}
          {#if preset.keys}<a href={preset.keys} target="_blank" rel="noreferrer">{t('storage.how.open', { name: preset.name })}</a>{/if}
        </li>
        <li>{t('storage.how.test')}</li>
      </ol>
      <p>{t('storage.how.direct')}</p>
    </div>
  </div>
{/if}

<style>
  .split {
    display: grid;
    grid-template-columns: minmax(0, 1fr) 264px;
    align-items: start;
    gap: 48px;
  }
  .stack {
    display: grid;
    gap: 20px;
  }
  .group {
    display: grid;
    gap: 7px;
  }
  .group b {
    font-weight: 600;
    font-size: var(--t-13);
  }
  .pair {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(220px, 100%), 1fr));
    gap: 18px 20px;
  }
  .error {
    font-size: var(--t-13);
    color: var(--bad);
  }
  .side {
    display: grid;
    gap: 12px;
    font-size: var(--t-13);
    color: var(--ink-2);
  }
  h2 {
    font-size: var(--t-14);
    font-weight: 650;
    color: var(--ink);
  }
  ol {
    display: grid;
    gap: 8px;
    padding-left: 18px;
    list-style: decimal;
  }
  .state {
    display: grid;
    justify-items: start;
    gap: 6px;
    margin-bottom: 12px;
    padding-bottom: 20px;
    border-bottom: 1px solid var(--line);
    overflow-wrap: anywhere;
  }
  .state :global(button) {
    margin-top: 6px;
  }
  .on {
    display: flex;
    align-items: center;
    gap: 8px;
    font-weight: 600;
    font-size: var(--t-14);
    color: var(--ok);
  }
  @media (max-width: 999px) {
    .split {
      grid-template-columns: minmax(0, 1fr);
      gap: 28px;
    }
  }
</style>
