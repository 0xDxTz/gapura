<script lang="ts">
  import CircleAlert from '@lucide/svelte/icons/circle-alert'
  import { confirm } from '$lib/confirm.svelte'
  import type { Form } from '$lib/form.svelte'
  import { t } from '$lib/i18n'
  import { router } from '$lib/router/router.svelte'
  import Button from './Button.svelte'

  /**
   * The one save button of a long form, always in reach at the bottom of the
   * window. Put it last inside the <form>. While it is shown, leaving the page
   * asks first.
   */
  interface Props {
    form: Form
    /** Something would be lost by leaving. */
    dirty: boolean
    /** Shown even when nothing changed, for things that do not exist yet. */
    always?: boolean
    /** What changed, or what saving means; one line. */
    text?: string
    action?: string
    /** Something above is known to be wrong. */
    disabled?: boolean
    ondiscard?: () => void
  }
  let { form, dirty, always = false, text, action, disabled = false, ondiscard }: Props = $props()

  const leave = () =>
    confirm({ title: t('savebar.ask'), body: t('savebar.ask.body'), action: t('savebar.ask.action'), danger: true })
  $effect(() => (dirty && !form.busy ? router.guard(leave) : undefined))

  // A field that was refused may be far above.
  let bar = $state<HTMLElement>()
  $effect(() => {
    if (!Object.keys(form.fields).length) return
    const field = bar?.closest('form')?.querySelector<HTMLElement>('[aria-invalid="true"]')
    field?.scrollIntoView({ block: 'center', behavior: 'smooth' })
    field?.focus({ preventScroll: true })
  })
</script>

{#if dirty || always || form.message}
  <div class="bar" role="group" bind:this={bar}>
    {#if form.message}
      <p class="bad" role="alert"><CircleAlert size={16} />{form.message}</p>
    {:else}
      <p>{#if dirty}<b>{t('savebar.unsaved')}</b>{/if}{#if text}<span class="clip" title={text}>{text}</span>{/if}</p>
    {/if}
    {#if ondiscard && dirty}<Button variant="quiet" onclick={ondiscard} disabled={form.busy}>{t('savebar.discard')}</Button>{/if}
    <Button type="submit" variant="primary" busy={form.busy} {disabled}>{action ?? t('savebar.save')}</Button>
  </div>
{/if}

<style>
  .bar {
    position: sticky;
    bottom: 16px;
    z-index: 3;
    display: flex;
    align-items: center;
    gap: 8px;
    margin-top: 24px;
    padding: 9px 9px 9px 18px;
    border: 1px solid var(--line);
    border-radius: 12px;
    background: var(--surface);
    box-shadow: var(--shadow);
    animation: rise var(--calm) var(--ease);
  }
  p {
    flex: 1;
    display: flex;
    align-items: baseline;
    gap: 10px;
    min-width: 0;
  }
  b {
    font-weight: 650;
    white-space: nowrap;
  }
  span {
    color: var(--ink-2);
    font-size: var(--t-13);
  }
  .bad {
    align-items: center;
    color: var(--bad);
  }
  @keyframes rise {
    from {
      opacity: 0;
      transform: translateY(10px);
    }
  }
  @media (max-width: 599px) {
    .bar {
      bottom: calc(8px + env(safe-area-inset-bottom));
      margin-inline: -8px;
      padding-left: 14px;
    }
    p {
      flex-direction: column;
      gap: 0;
    }
    p.bad {
      flex-direction: row;
      gap: 8px;
      font-size: var(--t-13);
    }
    span {
      max-width: 100%;
    }
  }
</style>
