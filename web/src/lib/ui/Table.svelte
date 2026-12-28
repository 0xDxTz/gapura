<script lang="ts" generics="R, C extends string">
  import { t } from '$lib/i18n'
  import type { Snippet } from 'svelte'

  /**
   * Rows with columns. On a phone every row becomes a small block: the first
   * column as its title, the others as "label value" lines.
   */
  interface Props {
    /** Read aloud as the table's name. */
    label: string
    columns: readonly { key: C; label: string; align?: 'end'; width?: string; /** No label on phones. */ bare?: boolean }[]
    rows: readonly R[]
    rowKey: (row: R) => string
    cell: Snippet<[row: R, column: C]>
    /** Buttons at the end of a row. */
    actions?: Snippet<[row: R]>
    /** Makes the first cell a link that covers the row. */
    href?: (row: R) => string | undefined
  }
  let { label, columns, rows, rowKey, cell, actions, href }: Props = $props()
</script>

<table aria-label={label}>
  <thead>
    <tr>
      {#each columns as column (column.key)}
        <th scope="col" class={column.align} style:width={column.width}>{column.label}</th>
      {/each}
      {#if actions}<th class="tail"><span class="sr">{t('ui.actions')}</span></th>{/if}
    </tr>
  </thead>
  <tbody>
    {#each rows as row (rowKey(row))}
      {const to = $derived(href?.(row))}
      <tr class={{ link: to }}>
        {#each columns as column, i (column.key)}
          <td class={[column.align, i === 0 && 'first', column.bare && 'bare']} data-label={column.label}>
            {#if i === 0 && to}
              <a href={to}>{@render cell(row, column.key)}</a>
            {:else}
              {@render cell(row, column.key)}
            {/if}
          </td>
        {/each}
        {#if actions}<td class="tail">{@render actions(row)}</td>{/if}
      </tr>
    {/each}
  </tbody>
</table>

<style>
  table {
    width: 100%;
    border-collapse: collapse;
    background: var(--surface);
    border-radius: var(--r-panel);
    box-shadow: 0 0 0 1px var(--line);
  }
  th {
    height: 38px;
    padding: 0 16px;
    text-align: left;
    font-size: var(--t-13);
    font-weight: 500;
    color: var(--ink-2);
    white-space: nowrap;
  }
  td {
    height: 56px;
    padding: 8px 16px;
    border-top: 1px solid var(--line);
  }
  .end {
    text-align: right;
    font-variant-numeric: tabular-nums;
  }
  .first {
    font-weight: 600;
  }
  .tail {
    position: relative;
    z-index: 1;
    width: 0;
    padding-left: 0;
    padding-right: 8px;
    white-space: nowrap;
    text-align: right;
  }
  tr.link {
    position: relative;
  }
  tr.link:hover td {
    background: var(--raised);
  }
  tr:last-child td:first-child {
    border-bottom-left-radius: var(--r-panel);
  }
  tr:last-child td:last-child {
    border-bottom-right-radius: var(--r-panel);
  }
  td a {
    color: inherit;
    text-decoration: none;
  }
  .first > a::after {
    content: '';
    position: absolute;
    inset: 0;
    border-radius: inherit;
  }
  .first > a:focus-visible {
    outline: none;
  }
  .first > a:focus-visible::after {
    outline: 2px solid var(--gold-ink);
    outline-offset: -2px;
  }

  @media (max-width: 719px) {
    table,
    tbody {
      display: block;
    }
    thead {
      display: none;
    }
    tr {
      position: relative;
      display: grid;
      gap: 6px;
      padding: 12px 16px;
    }
    tr + tr {
      border-top: 1px solid var(--line);
    }
    td {
      display: flex;
      justify-content: space-between;
      gap: 16px;
      height: auto;
      padding: 0;
      border: 0;
      text-align: right;
      background: none !important;
    }
    td:not(.first, .tail, .bare)::before {
      content: attr(data-label);
      color: var(--ink-2);
      text-align: left;
    }
    .first,
    .bare {
      justify-content: flex-start;
      text-align: left;
    }
    .first {
      padding-right: 48px;
    }
    .tail {
      position: absolute;
      top: 4px;
      right: 8px;
      width: auto;
    }
  }
</style>
