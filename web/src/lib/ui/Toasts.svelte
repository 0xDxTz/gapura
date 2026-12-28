<script lang="ts">
  import CircleAlert from '@lucide/svelte/icons/circle-alert'
  import CircleCheck from '@lucide/svelte/icons/circle-check'
  import X from '@lucide/svelte/icons/x'
  import { t } from '$lib/i18n'
  import { toasts, type Toast } from '$lib/toasts.svelte'
  import type { Attachment } from 'svelte/attachments'

  // Mounted once by App; add with toasts.ok() and toasts.error().
  let host = $state<HTMLElement>()

  $effect(() => {
    // Showing it again lifts the stack above a dialog that opened meanwhile.
    if (!toasts.items.length || !host) return
    if (host.matches(':popover-open')) host.hidePopover()
    host.showPopover()
  })

  /** Leaves by itself, but not while it is being read or pointed at. */
  const expire = (toast: Toast): Attachment<HTMLElement> => (el) => {
    const time = toast.tone === 'bad' ? 9000 : toast.action ? 7000 : 4000
    let timer = setTimeout(() => toasts.dismiss(toast.id), time)
    const hold = () => clearTimeout(timer)
    const resume = () => {
      hold()
      timer = setTimeout(() => toasts.dismiss(toast.id), time / 2)
    }
    el.addEventListener('pointerenter', hold)
    el.addEventListener('pointerleave', resume)
    el.addEventListener('focusin', hold)
    el.addEventListener('focusout', resume)
    return hold
  }
</script>

<div class="host" popover="manual" bind:this={host} aria-live="polite">
  {#each toasts.items as toast (toast.id)}
    <div class="toast {toast.tone}" role={toast.tone === 'bad' ? 'alert' : 'status'} {@attach expire(toast)}>
      {#if toast.tone === 'bad'}<CircleAlert size={18} />{:else}<CircleCheck size={18} />{/if}
      <p>{toast.text}</p>
      {#if toast.action}
        <button
          class="action"
          type="button"
          onclick={() => {
            toast.action?.run()
            toasts.dismiss(toast.id)
          }}>{toast.action.label}</button
        >
      {/if}
      <button class="close" type="button" aria-label={t('ui.dismiss')} onclick={() => toasts.dismiss(toast.id)}>
        <X size={16} />
      </button>
    </div>
  {/each}
</div>

<style>
  .host {
    position: fixed;
    inset: auto 20px calc(20px + env(safe-area-inset-bottom)) auto;
    margin: 0;
    padding: 0;
    border: 0;
    background: none;
    overflow: visible;
    width: min(380px, calc(100vw - 24px));
  }
  .host:popover-open {
    display: grid;
    gap: 8px;
  }
  .toast {
    display: flex;
    align-items: flex-start;
    gap: 10px;
    padding: 11px 8px 11px 14px;
    border: 1px solid var(--line);
    border-radius: var(--r-panel);
    background: var(--surface);
    color: var(--ink);
    box-shadow: var(--shadow);
    animation: rise var(--calm) var(--ease);
  }
  .toast > :global(svg) {
    margin-top: 1px;
  }
  .ok > :global(svg) {
    color: var(--ok);
  }
  .bad > :global(svg) {
    color: var(--bad);
  }
  p {
    flex: 1;
    overflow-wrap: anywhere;
  }
  .action {
    padding: 0 4px;
    font-weight: 600;
    color: var(--gold-ink);
  }
  .close {
    display: grid;
    place-items: center;
    width: 28px;
    height: 22px;
    color: var(--ink-3);
    border-radius: var(--r-small);
  }
  .close:hover {
    color: var(--ink);
  }
  @keyframes rise {
    from {
      opacity: 0;
      transform: translateY(10px);
    }
  }
  @media (max-width: 599px) {
    .host {
      right: 12px;
      bottom: calc(12px + env(safe-area-inset-bottom));
    }
  }
</style>
