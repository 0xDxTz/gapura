<script lang="ts">
  import ChevronDown from '@lucide/svelte/icons/chevron-down'
  import type { EventGroup } from '$lib/activity'
  import { t, type PlainKey } from '$lib/i18n'
  import Checkbox from '$ui/Checkbox.svelte'
  import { EVENTS, GROUPS, groupState, isOn, toggleEvent, toggleGroup } from './events'

  /** Groups to tick as a whole, or to open and tick one by one. */
  let { events = $bindable() }: { events: string[] } = $props()
  let open = $state<EventGroup | null>(null)

  const label = (event: string) => t(`webhooks.event.${event}` as PlainKey)
  const picked = (group: EventGroup) =>
    EVENTS[group].filter((name) => isOn(events, `${group}.${name}`)).map((name) => label(`${group}.${name}`)).join(', ')
</script>

<ul>
  {#each GROUPS as group (group)}
    {const state = $derived(groupState(events, group))}
    <li class={{ open: open === group }}>
      <div class="head">
        <Checkbox
          bare
          label={t(`activity.group.${group}`)}
          indeterminate={state === 'some'}
          bind:checked={() => state === 'all', () => (events = toggleGroup(events, group))}
        />
        <button type="button" aria-expanded={open === group} onclick={() => (open = open === group ? null : group)}>
          <b>{t(`activity.group.${group}`)}</b>
          <small class="clip">{state === 'all' ? t('webhooks.group.all') : picked(group)}</small>
          <ChevronDown size={16} />
        </button>
      </div>
      {#if open === group}
        <div class="events">
          {#each EVENTS[group] as name (name)}
            {const event = `${group}.${name}`}
            <Checkbox label={label(event)} title={event} bind:checked={() => isOn(events, event), () => (events = toggleEvent(events, event))} />
          {/each}
        </div>
      {/if}
    </li>
  {/each}
</ul>

<style>
  ul {
    border: 1px solid var(--line);
    border-radius: var(--r-control);
  }
  li + li {
    border-top: 1px solid var(--line);
  }
  .head {
    display: flex;
    align-items: center;
    padding-left: 14px;
  }
  button {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr) 16px;
    align-items: center;
    gap: 14px;
    flex: 1;
    min-width: 0;
    height: calc(var(--control) + 4px);
    padding: 0 12px 0 10px;
    border-radius: 0 var(--r-control) var(--r-control) 0;
    text-align: left;
  }
  button:hover {
    background: var(--raised);
  }
  button:focus-visible {
    outline-offset: -2px;
  }
  b {
    font-weight: 600;
  }
  small {
    font-size: var(--t-13);
    color: var(--ink-2);
    text-align: right;
  }
  button > :global(svg) {
    color: var(--ink-3);
    transition: rotate var(--calm) var(--ease);
  }
  .open button > :global(svg) {
    rotate: 180deg;
  }
  .events {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(190px, 1fr));
    gap: 2px 20px;
    padding: 4px 14px 12px 42px;
  }
</style>
