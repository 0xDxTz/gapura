<script lang="ts">
  import FileUp from '@lucide/svelte/icons/file-up'
  import Pencil from '@lucide/svelte/icons/pencil'
  import TriangleAlert from '@lucide/svelte/icons/triangle-alert'
  import { api, ApiError, type ImportTemplateResult } from '$lib/api'
  import { Form } from '$lib/form.svelte'
  import { fmt, t } from '$lib/i18n'
  import { href, router } from '$lib/router/router.svelte'
  import { toasts } from '$lib/toasts.svelte'
  import Button from '$ui/Button.svelte'
  import Emblem from '$ui/Emblem.svelte'
  import Fold from '$ui/Fold.svelte'
  import FormError from '$ui/FormError.svelte'
  import Spinner from '$ui/Spinner.svelte'
  import { tick } from 'svelte'
  import Code from './Code.svelte'

  /** Far above any template; stops someone who dropped the wrong file. */
  const MAX_BYTES = 1 << 20

  let content = $state('')
  let result = $state.raw<ImportTemplateResult | null>(null)
  let problems = $state.raw<string[]>([])
  let checking = $state(false)
  let over = $state(false)
  let area = $state<HTMLTextAreaElement>()
  let picker = $state<HTMLInputElement>()
  let turn = 0
  let timer: ReturnType<typeof setTimeout>

  /** A dry run after every pause in typing: nothing is saved, so asking costs nothing. */
  function changed(wait = 500) {
    clearTimeout(timer)
    turn++
    save.reset()
    if (!content.trim()) {
      result = null
      problems = []
      checking = false
      return
    }
    // Eggs are often saved on a single line, which nobody can read.
    if (/^\{[^\n]+$/.test(content.trim())) {
      try {
        content = JSON.stringify(JSON.parse(content), null, 2)
      } catch {
        // Not finished, or not JSON: the check will say so.
      }
    }
    checking = true
    timer = setTimeout(check, wait)
  }

  async function check() {
    const mine = ++turn
    try {
      const got = await api.templates.import({ content, dry_run: true })
      if (mine !== turn) return
      result = got
      problems = []
    } catch (e) {
      if (mine !== turn) return
      result = null
      problems = e instanceof ApiError ? (e.fields.content ?? e.message).split('\n') : [t('error.internal')]
    }
    checking = false
  }

  async function open(file?: File) {
    if (!file) return
    if (file.size > MAX_BYTES) return toasts.error(t('templates.import.large', { name: file.name }))
    content = await file.text()
    changed(0)
  }

  function editYaml() {
    content = result!.yaml
    changed(0)
    area?.focus()
    area?.setSelectionRange(0, 0)
    if (area) area.scrollTop = 0
  }

  /** "line 12: …" takes you to line 12. */
  const lineOf = (problem: string) => Number(/^line (\d+):/.exec(problem)?.[1] ?? 0)
  async function jump(line: number) {
    const lines = content.split('\n')
    const start = lines.slice(0, line - 1).reduce((n, l) => n + l.length + 1, 0)
    await tick()
    area!.focus()
    area!.setSelectionRange(start, start + (lines[line - 1]?.length ?? 0))
    area!.scrollTop = Math.max(0, (line - 4) * 20)
  }

  const save = new Form()
  const submit = save.submit(async () => {
    const { template } = await api.templates.import({ content, dry_run: false })
    toasts.ok(t('templates.saved', { name: template.name }))
    await router.go(href('admin.template', { id: template.id }))
  })
</script>

<div class="split">
  <!-- svelte-ignore a11y_no_static_element_interactions -->
  <div
    class={['editor', { over }]}
    ondragover={(e) => (e.preventDefault(), (over = true))}
    ondragleave={() => (over = false)}
    ondrop={(e) => {
      e.preventDefault()
      over = false
      void open(e.dataTransfer?.files[0])
    }}
  >
    <div class="bar">
      <label for="template-source">{t('templates.source.label')}</label>
      <Button size="small" icon={FileUp} onclick={() => picker?.click()}>{t('templates.import.file')}</Button>
      <input
        bind:this={picker}
        type="file"
        accept=".json,.yaml,.yml"
        hidden
        onchange={(e) => {
          void open(e.currentTarget.files?.[0])
          e.currentTarget.value = ''
        }}
      />
    </div>
    <textarea
      id="template-source"
      bind:this={area}
      bind:value={content}
      oninput={() => changed()}
      placeholder={t('templates.import.placeholder')}
      spellcheck={false}
      autocapitalize="off"
      wrap="off"
    ></textarea>
  </div>

  <div class="outcome" aria-live="polite">
    {#if problems.length}
      <h2 class="bad"><TriangleAlert size={18} />{t('templates.import.failed')}</h2>
      <ul class="problems">
        {#each problems as problem, i (i)}
          {const line = $derived(lineOf(problem))}
          <li>
            {#if line}
              <button type="button" onclick={() => jump(line)}>{t('templates.import.line', { n: line })}</button>
              {problem.replace(/^line \d+: /, '')}
            {:else}{problem}{/if}
          </li>
        {/each}
      </ul>
    {:else if result}
      {const template = $derived(result.template)}
      <div class={['found', { stale: checking }]}>
        <div class="who">
          <Emblem seed={template.id} color={template.color ?? ''} size={56} />
          <div>
            <h2>{template.name}</h2>
            <p>{t(result.source === 'pterodactyl' ? 'templates.import.egg' : 'templates.import.own')}</p>
          </div>
        </div>
        <p>{template.description}</p>
        <dl>
          <dt>{t('templates.id')}</dt>
          <dd class="mono">{template.id}</dd>
          <dt>{t('create.settings')}</dt>
          <dd>{template.variables.map((v) => v.name).join(', ') || t('templates.none')}</dd>
          <dt>{t('create.ports')}</dt>
          <dd>{template.ports.map((p) => `${p.name} ${p.default}`).join(', ')}</dd>
          <dt>{t('stat.memory')}</dt>
          <dd>{fmt.megabytes(template.limits.memory_mb)}</dd>
          <dt>{t('templates.start')}</dt>
          <dd class="mono">{template.start}</dd>
        </dl>

        {#if result.warnings.length}
          <section class="warnings">
            <h3><TriangleAlert size={16} />{t('templates.warnings', { n: result.warnings.length })}</h3>
            <ul>
              {#each result.warnings as warning (warning)}<li>{warning}</li>{/each}
            </ul>
            {#if result.source === 'pterodactyl'}
              <Button size="small" icon={Pencil} onclick={editYaml}>{t('templates.import.edit')}</Button>
            {/if}
          </section>
        {/if}

        {#if result.source === 'pterodactyl'}
          <Fold title={t('templates.yaml')} text={t('templates.yaml.text')}><Code text={result.yaml} /></Fold>
        {/if}

        <FormError message={save.message || save.fields.content || ''} />
        <div class="save">
          <Button variant="primary" busy={save.busy} disabled={checking} onclick={submit}>{t('templates.save')}</Button>
        </div>
      </div>
    {:else if checking}
      <p class="wait"><Spinner /> {t('templates.import.checking')}</p>
    {:else}
      <h2>{t('templates.import.what')}</h2>
      <ul class="hints">
        <li>{t('templates.import.hint.egg')}</li>
        <li>{t('templates.import.hint.yaml')}</li>
        <li>{t('templates.import.hint.safe')}</li>
      </ul>
      <p class="trust">{t('templates.import.trust')}</p>
    {/if}
  </div>
</div>

<style>
  .split {
    display: grid;
    grid-template-columns: minmax(0, 1.15fr) minmax(0, 1fr);
    align-items: start;
    gap: 40px;
  }
  .editor {
    display: flex;
    flex-direction: column;
    height: calc(100dvh - 210px);
    min-height: 380px;
    border: 1px solid var(--line);
    border-radius: var(--r-panel);
    background: var(--surface);
    overflow: hidden;
  }
  .editor:focus-within {
    border-color: var(--edge);
  }
  .over {
    border-color: var(--gold-ink);
    box-shadow: 0 0 0 1px var(--gold-ink);
  }
  .bar {
    display: flex;
    align-items: center;
    justify-content: space-between;
    min-height: 48px;
    padding: 0 8px 0 16px;
    border-bottom: 1px solid var(--line);
  }
  label {
    font-weight: 600;
    font-size: var(--t-13);
  }
  textarea {
    flex: 1;
    padding: 14px 16px;
    border: 0;
    background: none;
    outline: none;
    resize: none;
    font: 400 var(--t-13) / 20px var(--mono);
    font-feature-settings: 'calt' 0;
    tab-size: 2;
  }
  textarea::placeholder {
    color: var(--ink-3);
    opacity: 1;
  }
  .found {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 18px;
    transition: opacity var(--calm);
  }
  .stale {
    opacity: 0.6;
  }
  .who {
    display: flex;
    align-items: center;
    gap: 16px;
  }
  h2 {
    font-size: var(--t-20);
    font-weight: 650;
    letter-spacing: -0.01em;
  }
  p,
  .hints {
    color: var(--ink-2);
  }
  dl {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr);
    gap: 8px 24px;
    padding: 16px 0;
    border-block: 1px solid var(--line);
  }
  dt {
    font-size: var(--t-13);
    line-height: 21px;
    color: var(--ink-2);
  }
  dd {
    overflow-wrap: anywhere;
  }
  .warnings {
    display: grid;
    gap: 10px;
    justify-items: start;
  }
  h3 {
    display: flex;
    align-items: center;
    gap: 8px;
    font-weight: 650;
  }
  h3 :global(svg) {
    color: var(--warn);
  }
  .warnings ul,
  .hints {
    display: grid;
    gap: 8px;
  }
  .warnings li,
  .hints li {
    position: relative;
    padding-left: 24px;
    color: var(--ink-2);
  }
  .warnings li::before,
  .hints li::before {
    content: '';
    position: absolute;
    left: 6px;
    top: 9px;
    width: 4px;
    height: 4px;
    border-radius: 1px;
    rotate: 45deg;
    background: var(--ink-3);
  }
  .bad {
    display: flex;
    align-items: center;
    gap: 10px;
    margin-bottom: 14px;
    font-size: var(--t-16);
  }
  .bad :global(svg) {
    color: var(--bad);
  }
  .problems {
    display: grid;
    gap: 10px;
    color: var(--ink-2);
    overflow-wrap: anywhere;
  }
  .problems button {
    margin-right: 6px;
    font-weight: 600;
    color: var(--gold-ink);
    text-decoration: underline;
    text-underline-offset: 0.2em;
  }
  .hints {
    margin: 14px 0 18px;
  }
  .wait {
    display: flex;
    align-items: center;
    gap: 10px;
  }
  .save {
    display: flex;
  }
  @media (max-width: 999px) {
    .split {
      grid-template-columns: minmax(0, 1fr);
      gap: 24px;
    }
    .editor {
      height: 42dvh;
      min-height: 260px;
    }
  }
</style>
