<script lang="ts" generics="Row extends object">
  import { t } from '$lib/i18n';
  import { fitTable } from '$lib/shared/actions/fitTable';
  import { cn } from '$lib/shared/utils/helpers';

  export let columns: { key: string; label: string; sortable?: boolean; align?: 'left' | 'center' | 'right'; width?: string }[] = [];
  export let data: Row[] = [];
  export let sortKey = '';
  export let sortDirection: 'asc' | 'desc' = 'asc';
  export let rowKey = 'id';
  export let loading = false;
  export let emptyMessage = t('No data available');
  export let stickyHeader = false;

  // Rows the caller renders itself cannot be sorted here
  $: canSort = !$$slots.default;
  $: rows = sortKey && canSort ? [...data].sort((a, b) => compare(getValue(a, sortKey), getValue(b, sortKey)) * (sortDirection === 'asc' ? 1 : -1)) : data;

  function compare(a: unknown, b: unknown): number {
    if (a === b) return 0;
    if (a === null || a === undefined || a === '') return -1;
    if (b === null || b === undefined || b === '') return 1;
    if (typeof a === 'number' && typeof b === 'number') return a - b;
    return String(a).localeCompare(String(b), undefined, { numeric: true });
  }

  function handleSort(column: typeof columns[0]) {
    if (!column.sortable || !canSort) return;
    if (sortKey === column.key) {
      sortDirection = sortDirection === 'asc' ? 'desc' : 'asc';
    } else {
      sortKey = column.key;
      sortDirection = 'asc';
    }
  }

  // Cells look values up by column key, which the row type does not know about
  function getValue(row: Row, key: string): any {
    return (row as Record<string, unknown>)[key];
  }

  function getAlignment(column: typeof columns[0]) {
    return column.align ?? 'left';
  }
</script>

<div class="overflow-x-auto rounded-md border border-gray-200 dark:border-gray-700">
  <table use:fitTable class={cn('w-full text-sm', $$slots.default && 'custom-rows')}>
    <thead class={cn('bg-gray-50 dark:bg-gray-900/40', stickyHeader && 'sticky top-0 z-10')}>
      <tr>
        {#each columns as column}
          <th
            class={cn(
              'whitespace-nowrap px-4 py-2.5 text-xs font-semibold',
              'text-gray-500 dark:text-gray-400',
              column.sortable && canSort && 'cursor-pointer select-none hover:bg-gray-100 dark:hover:bg-gray-800',
              getAlignment(column) === 'left' && 'text-left',
              getAlignment(column) === 'center' && 'text-center',
              getAlignment(column) === 'right' && 'text-right'
            )}
            style={column.width ? `width: ${column.width}` : ''}
            on:click={() => handleSort(column)}
          >
            <div class={cn('flex items-center gap-1.5', getAlignment(column) === 'right' && 'justify-end', getAlignment(column) === 'center' && 'justify-center')}>
              <span>{column.label}</span>
              {#if column.sortable && canSort}
                <span class="text-gray-400">
                  {#if sortKey === column.key}
                    {#if sortDirection === 'asc'}
                      <svg class="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                        <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M5 15l7-7 7 7" />
                      </svg>
                    {:else}
                      <svg class="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                        <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M19 9l-7 7-7-7" />
                      </svg>
                    {/if}
                  {:else}
                    <svg class="w-4 h-4 opacity-50" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                      <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M7 16V4m0 0L3 8m4-4l4 4m6 0v12m0 0l4-4m-4 4l-4-4" />
                    </svg>
                  {/if}
                </span>
              {/if}
            </div>
          </th>
        {/each}
      </tr>
    </thead>
    {#if $$slots.default}
      <!-- The caller renders its own <tbody> -->
      <slot />
    {:else}
    <tbody class="divide-y divide-gray-200 dark:divide-gray-700">
      {#if loading}
        <tr>
          <td colspan={columns.length} class="px-6 py-12 text-center">
            <div class="flex justify-center">
              <slot name="loading">
                <svg class="animate-spin h-8 w-8 text-primary-600" fill="none" viewBox="0 0 24 24">
                  <circle class="opacity-25" cx="12" cy="12" r="10" stroke="currentColor" stroke-width="4" />
                  <path class="opacity-75" fill="currentColor" d="M4 12a8 8 0 018-8V0C5.373 0 0 5.373 0 12h4zm2 5.291A7.962 7.962 0 014 12H0c0 3.042 1.135 5.824 3 7.938l3-2.647z" />
                </svg>
              </slot>
            </div>
          </td>
        </tr>
      {:else if rows.length === 0}
        <tr>
          <td colspan={columns.length} class="px-6 py-12 text-center text-gray-500 dark:text-gray-400">
            {emptyMessage}
          </td>
        </tr>
      {:else}
        {#each rows as row, index (getValue(row, rowKey) ?? index)}
          <tr class="hover:bg-gray-50 dark:hover:bg-gray-800/50 transition-colors">
            {#each columns as column}
              <td
                class={cn(
                  'px-4 py-3',
                  'text-gray-900 dark:text-gray-100',
                  getAlignment(column) === 'left' && 'text-left',
                  getAlignment(column) === 'center' && 'text-center',
                  getAlignment(column) === 'right' && 'text-right'
                )}
              >
                <slot name="cell" {row} {column} value={getValue(row, column.key)}>
                  {getValue(row, column.key) ?? ''}
                </slot>
              </td>
            {/each}
          </tr>
        {/each}
      {/if}
    </tbody>
    {/if}
  </table>
</div>

<style>
  /* Match the header padding for rows rendered by the caller. :where keeps this easy to override. */
  :where(.custom-rows) :global(:where(tbody tr + tr)) {
    border-top: 1px solid var(--line);
  }
  :where(.custom-rows) :global(:where(tbody td)) {
    padding: 0.75rem 1rem;
  }
</style>
