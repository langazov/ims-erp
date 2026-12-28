<script lang="ts">
  import { t } from '$lib/i18n';
  import { createEventDispatcher } from 'svelte';
  import { cn } from '$lib/shared/utils/helpers';
  import Button from '../forms/Button.svelte';

  export let currentPage: number = 1;
  export let totalPages: number = 1;
  export let totalItems: number = 0;
  export let pageSize: number = 10;
  export let pageSizeOptions: number[] = [10, 25, 50, 100];
  export let showPageSizeSelector = true;
  export let showItemCount = true;
  export let siblingCount: number = 1;

  /** The page to load. Bind `pageSize` too, a new size starts at page 1. */
  const dispatch = createEventDispatcher<{ pageChange: number }>();

  $: startItem = Math.min((currentPage - 1) * pageSize + 1, totalItems);
  $: sizes = [...new Set([...pageSizeOptions, pageSize])].sort((a, b) => a - b);
  $: pages = pageNumbers(currentPage, totalPages);
  $: endItem = Math.min(currentPage * pageSize, totalItems);

  function pageNumbers(currentPage: number, totalPages: number): (number | string)[] {
    const pages: (number | string)[] = [];
    
    if (totalPages <= 7) {
      for (let i = 1; i <= totalPages; i++) {
        pages.push(i);
      }
    } else {
      if (currentPage <= 3) {
        pages.push(1, 2, 3, 4, '...', totalPages);
      } else if (currentPage >= totalPages - 2) {
        pages.push(1, '...', totalPages - 3, totalPages - 2, totalPages - 1, totalPages);
      } else {
        pages.push(1, '...', currentPage - 1, currentPage, currentPage + 1, '...', totalPages);
      }
    }
    
    return pages;
  }

  function handlePageChange(page: number) {
    if (page >= 1 && page <= totalPages && page !== currentPage) {
      currentPage = page;
      dispatch('pageChange', page);
    }
  }

  function handlePageSizeChange(event: Event) {
    const target = event.target as HTMLSelectElement;
    pageSize = parseInt(target.value);
    currentPage = 1;
    dispatch('pageChange', 1);
  }
</script>

<div class={cn('mt-4 flex flex-wrap items-center justify-between gap-x-4 gap-y-3', $$props.class)}>
  {#if showItemCount}
    <div class="text-sm text-gray-600 dark:text-gray-400">
      {t('Showing')} <span class="font-medium">{startItem}</span> {t('to')} <span class="font-medium">{endItem}</span>
      {t('of')} <span class="font-medium">{totalItems}</span> {t('results')}
    </div>
  {/if}

  <div class="flex flex-wrap items-center gap-1.5">
    <Button
      aria-label={t('Previous page')}
      variant="secondary"
      size="sm"
      disabled={currentPage <= 1}
      on:click={() => handlePageChange(currentPage - 1)}
    >
      <svg class="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24">
        <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M15 19l-7-7 7-7" />
      </svg>
    </Button>

    {#each pages as page}
      {#if page === '...'}
        <span class="px-1 text-sm text-gray-500">…</span>
      {:else}
        <Button
          variant={currentPage === page ? 'primary' : 'secondary'}
          size="sm"
          on:click={() => handlePageChange(page as number)}
        >
          {page}
        </Button>
      {/if}
    {/each}

    <Button
      aria-label={t('Next page')}
      variant="secondary"
      size="sm"
      disabled={currentPage >= totalPages}
      on:click={() => handlePageChange(currentPage + 1)}
    >
      <svg class="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24">
        <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M9 5l7 7-7 7" />
      </svg>
    </Button>
  </div>

  {#if showPageSizeSelector}
    <div class="flex items-center gap-2">
      <span class="text-sm text-gray-600 dark:text-gray-400">{t('Show')}</span>
      <select
        aria-label={t('per page')}
        class="min-h-8 rounded-md border border-gray-300 dark:border-gray-600 bg-white dark:bg-gray-800 text-sm px-2 py-1"
        value={pageSize}
        on:change={handlePageSizeChange}
      >
        {#each sizes as size}
          <option value={size}>{size}</option>
        {/each}
      </select>
      <span class="text-sm text-gray-600 dark:text-gray-400">{t('per page')}</span>
    </div>
  {/if}
</div>
