<script lang="ts">
  import ChevronLeft from '@lucide/svelte/icons/chevron-left'
  import type { Snippet } from 'svelte'

  interface Props {
    title: string
    /** One line under the title. */
    text?: string
    /** Link to the parent page. */
    back?: { href: string; label: string }
    /** Buttons on the right, the main one last. */
    actions?: Snippet
    /** Replaces `text` when it needs markup. */
    children?: Snippet
  }
  let { title, text, back, actions, children }: Props = $props()
</script>

<header>
  {#if back}<a href={back.href}><ChevronLeft size={16} />{back.label}</a>{/if}
  <h1>{title}</h1>
  {#if children}<div class="text">{@render children()}</div>{:else if text}<p class="text">{text}</p>{/if}
  {#if actions}<div class="actions">{@render actions()}</div>{/if}
</header>

<style>
  header {
    display: grid;
    grid-template: 'back actions' 'title actions' 'text actions' / minmax(0, 1fr) auto;
    align-items: end;
    column-gap: 16px;
    margin-bottom: 28px;
  }
  a {
    grid-area: back;
    justify-self: start;
    display: inline-flex;
    align-items: center;
    gap: 4px;
    margin: 0 0 8px -4px;
    font-weight: 600;
    font-size: var(--t-13);
    color: var(--ink-2);
    text-decoration: none;
  }
  a:hover {
    color: var(--ink);
  }
  h1 {
    grid-area: title;
    font-size: var(--t-28);
    font-weight: 650;
    letter-spacing: -0.02em;
    line-height: 1.25;
    overflow-wrap: anywhere;
  }
  .text {
    grid-area: text;
    margin-top: 4px;
    color: var(--ink-2);
  }
  .actions {
    grid-area: actions;
    display: flex;
    gap: 8px;
  }
  /* On a phone the text needs the full width; the buttons stay beside the title. */
  @media (max-width: 719px) {
    header {
      grid-template: 'back back' 'title actions' 'text text' / minmax(0, 1fr) auto;
      align-items: center;
      margin-bottom: 20px;
    }
  }
</style>
