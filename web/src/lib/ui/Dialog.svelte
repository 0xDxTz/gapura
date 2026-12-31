<script lang="ts">
  import X from '@lucide/svelte/icons/x'
  import { t } from '$lib/i18n'
  import type { Snippet } from 'svelte'
  import type { Attachment } from 'svelte/attachments'
  import IconButton from './IconButton.svelte'

  interface Props {
    open: boolean
    title: string
    /** Buttons at the bottom, the main one last. */
    actions?: Snippet
    children: Snippet
    width?: number
    /** Keeps the dialog open on Esc and outside clicks, while something is running. */
    locked?: boolean
    onclose?: () => void
  }
  let { open = $bindable(), title, actions, children, width = 460, locked = false, onclose }: Props = $props()
  const id = $props.id()

  // The native dialog traps focus and makes the page behind it inert.
  const show: Attachment<HTMLDialogElement> = (dialog) => {
    const back = document.activeElement as HTMLElement | null
    dialog.showModal()
    dialog.querySelector<HTMLElement>('[autofocus]')?.focus()
    return () => back?.focus({ preventScroll: true })
  }

  function close() {
    if (locked) return
    open = false
    onclose?.()
  }

  // Pressed and released outside: a text selection that ends out there is not a click.
  let pressedOutside = false
</script>

{#if open}
  <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_noninteractive_element_interactions -->
  <dialog
    {@attach show}
    aria-labelledby="{id}-title"
    style:--width="{width}px"
    oncancel={(e) => {
      e.preventDefault()
      close()
    }}
    onpointerdown={(e) => (pressedOutside = e.target === e.currentTarget)}
    onclick={(e) => pressedOutside && e.target === e.currentTarget && close()}
  >
    <div class="box">
      <header>
        <h2 id="{id}-title">{title}</h2>
        <IconButton icon={X} label={t('ui.close')} onclick={close} disabled={locked} />
      </header>
      <div class="body">{@render children()}</div>
      {#if actions}<footer>{@render actions()}</footer>{/if}
    </div>
  </dialog>
{/if}

<style>
  dialog {
    width: min(var(--width), calc(100vw - 32px));
    max-width: none;
    max-height: min(720px, calc(100dvh - 48px));
    padding: 0;
    border: 1px solid var(--line);
    border-radius: 12px;
    background: var(--surface);
    color: var(--ink);
    box-shadow: var(--shadow);
    animation: rise var(--calm) var(--ease);
  }
  dialog::backdrop {
    background: var(--backdrop);
    animation: fade var(--calm);
  }
  :global(html:has(dialog[open])) {
    overflow: hidden;
  }
  .box {
    display: flex;
    flex-direction: column;
    max-height: inherit;
  }
  header {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 16px;
    padding: 18px 14px 0 24px;
  }
  h2 {
    font-size: var(--t-20);
    font-weight: 650;
    letter-spacing: -0.01em;
    line-height: 1.3;
  }
  .body {
    position: relative; /* holds the texts for screen readers, or they would make the dialog itself scroll */
    overflow: auto;
    padding: 10px 24px 24px;
    overscroll-behavior: contain;
  }
  footer {
    display: flex;
    justify-content: flex-end;
    flex-wrap: wrap;
    gap: 8px;
    padding: 14px 24px;
    border-top: 1px solid var(--line);
  }
  @keyframes rise {
    from {
      opacity: 0;
      transform: translateY(8px);
    }
  }
  @keyframes fade {
    from {
      opacity: 0;
    }
  }
  /* On a phone the dialog stands on the bottom edge, where the thumb is. */
  @media (max-width: 599px) {
    dialog {
      width: 100%;
      max-height: 92dvh;
      margin: auto 0 0;
      border-width: 1px 0 0;
      border-radius: 14px 14px 0 0;
    }
    header {
      padding-left: 20px;
    }
    .body {
      padding-inline: 20px;
    }
    footer {
      padding: 14px 20px calc(14px + env(safe-area-inset-bottom));
    }
    footer > :global(*) {
      flex: 1;
    }
  }
</style>
