<script lang="ts">
  import ArrowRight from '@lucide/svelte/icons/arrow-right'
  import { api, ApiError, type Import } from '$lib/api'
  import { Form } from '$lib/form.svelte'
  import { t } from '$lib/i18n'
  import { href, router } from '$lib/router/router.svelte'
  import Button from '$ui/Button.svelte'
  import Field from '$ui/Field.svelte'
  import FormError from '$ui/FormError.svelte'
  import PageHeader from '$ui/PageHeader.svelte'
  import PasswordInput from '$ui/PasswordInput.svelte'
  import Rows from '$ui/Rows.svelte'
  import TextInput from '$ui/TextInput.svelte'
  import Time from '$ui/Time.svelte'

  let url = $state('')
  let applicationKey = $state('')
  let clientKey = $state('')
  let earlier = $state.raw<Import[]>([])

  // Only an extra on this page, so a failure is not worth a word.
  void api.imports.list().then((list) => (earlier = list), (e) => {
    if (!(e instanceof ApiError)) throw e
  })

  /** The old panel's own pages, once its address is known. */
  const base = $derived(URL.canParse(url.trim()) && /^https?:/.test(url.trim()) ? new URL(url.trim()).origin : '')

  const form = new Form()
  const look = form.submit(async () => {
    const made = await api.imports.create({ url: url.trim(), application_key: applicationKey.trim(), client_key: clientKey.trim() })
    await router.go(href('admin.import.run', { id: made.id }))
  })
</script>

<svelte:head><title>{t('import.title')}</title></svelte:head>

<PageHeader title={t('import.title')} text={t('import.text')} />

<div class="split">
  <form novalidate onsubmit={look}>
    <section>
      <Field label={t('import.url')} hint={t('import.url.hint')} error={form.fields.url}>
        <TextInput bind:value={url} mono type="url" autofocus autocomplete="off" autocapitalize="off" spellcheck={false} placeholder="https://panel.example.com" />
      </Field>
    </section>
    <section>
      <Field label={t('import.application')} error={form.fields.application_key}>
        <PasswordInput bind:value={applicationKey} autocomplete="off" placeholder="ptla_…" />
      </Field>
      <ol>
        <li>
          {t('import.application.where')}
          {#if base}<a href="{base}/admin/api" target="_blank" rel="noreferrer">{t('import.open')}</a>{/if}
        </li>
        <li>{t('import.application.rights')}</li>
      </ol>
    </section>
    <section>
      <Field label={t('import.client')} note={t('import.client.note')} error={form.fields.client_key}>
        <PasswordInput bind:value={clientKey} autocomplete="off" placeholder="ptlc_…" />
      </Field>
      <ol>
        <li>
          {t('import.client.where')}
          {#if base}<a href="{base}/account/api" target="_blank" rel="noreferrer">{t('import.open')}</a>{/if}
        </li>
        <li>{t('import.client.rights')}</li>
      </ol>
    </section>
    <footer>
      <FormError message={form.message} />
      <div class="go">
        <p>{form.busy ? t('import.looking') : t('import.safe')}</p>
        <Button type="submit" variant="primary" icon={form.busy ? undefined : ArrowRight} busy={form.busy}>{t('import.look')}</Button>
      </div>
    </footer>
  </form>

  <div class="side">
    <h2>{t('import.comes')}</h2>
    <ul>
      <li>{t('import.comes.users')}</li>
      <li>{t('import.comes.servers')}</li>
      <li>{t('import.comes.files')}</li>
    </ul>
    <h2>{t('import.stays')}</h2>
    <p>{t('import.stays.text')}</p>
  </div>
</div>

{#if earlier.length}
  <h2 class="earlier">{t('import.earlier')}</h2>
  <Rows label={t('import.earlier')} rows={earlier} rowKey={(i) => i.id}>
    {#snippet row(one)}
      <a class="one" href={href('admin.import.run', { id: one.id })}>
        <b class="clip">{one.url.replace(/^https?:\/\//, '')}</b>
        <span>{t(`import.state.${one.state as 'planned' | 'running' | 'done' | 'failed' | 'cancelled'}`)}</span>
        <span class="count">{t('import.count', { n: one.servers.length })}</span>
        <Time at={one.created_at} />
      </a>
    {/snippet}
  </Rows>
{/if}

<style>
  .split {
    display: grid;
    grid-template-columns: minmax(0, 1fr) 264px;
    align-items: start;
    gap: 48px;
  }
  form {
    border: 1px solid var(--line);
    border-radius: var(--r-panel);
    background: var(--surface);
  }
  section {
    padding: 20px 24px 22px;
    border-bottom: 1px solid var(--line);
  }
  ol {
    display: grid;
    gap: 5px;
    margin-top: 12px;
    padding-left: 18px;
    list-style: decimal;
    font-size: var(--t-13);
    color: var(--ink-2);
  }
  footer {
    display: grid;
    gap: 12px;
    padding: 14px 24px;
  }
  .go {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: flex-end;
    gap: 12px 20px;
  }
  .go p {
    flex: 1 1 220px;
    font-size: var(--t-13);
    color: var(--ink-2);
  }
  .side {
    display: grid;
    gap: 10px;
    font-size: var(--t-13);
    color: var(--ink-2);
  }
  h2 {
    font-size: var(--t-14);
    font-weight: 650;
    color: var(--ink);
  }
  .side h2 + p {
    margin-top: -4px;
  }
  .side ul {
    display: grid;
    gap: 6px;
    margin-bottom: 12px;
  }
  .side li {
    position: relative;
    padding-left: 18px;
  }
  .side li::before {
    content: '';
    position: absolute;
    left: 3px;
    top: 8px;
    width: 4px;
    height: 4px;
    border-radius: 1px;
    rotate: 45deg;
    background: var(--ink-3);
  }
  .earlier {
    margin: 40px 0 10px;
    font-size: var(--t-16);
  }
  .one {
    display: grid;
    grid-template-columns: minmax(0, 1fr) 140px 120px 130px;
    align-items: center;
    gap: 20px;
    min-height: 52px;
    padding: 8px 18px;
    border-radius: inherit;
    color: var(--ink-2);
    text-decoration: none;
  }
  .one:hover {
    background: var(--raised);
  }
  .one:focus-visible {
    outline-offset: -2px;
  }
  .one b {
    font-weight: 600;
    color: var(--ink);
  }
  @media (max-width: 999px) {
    .split {
      grid-template-columns: minmax(0, 1fr);
      gap: 28px;
    }
  }
  @media (max-width: 719px) {
    section,
    footer {
      padding-inline: 16px;
    }
    .one {
      grid-template-columns: minmax(0, 1fr) auto;
      gap: 2px 14px;
    }
    .count {
      display: none;
    }
  }
</style>
