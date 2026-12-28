<script lang="ts">
  import Icon from '$lib/shared/components/display/Icon.svelte';
  import { plural, t, value } from '$lib/i18n';
  import { goto } from '$lib/router';
  import { createEventDispatcher, onDestroy } from 'svelte';
  import { errorMessage } from '$lib/shared/api';
  import { searchEverything, type SearchResult } from '$lib/shared/api/activity';
  import { cn } from '$lib/shared/utils/helpers';
  import { fade, fly } from 'svelte/transition';
  import { clickOutside } from '$lib/shared/utils/helpers';

  export let isOpen = false;
  export let placeholder = t('Search anything...');

  const dispatch = createEventDispatcher();

  const RECENT_KEY = 'recent_searches';
  const icons: Record<SearchResult['type'], string> = { client: 'clients', product: 'products', order: 'orders', invoice: 'invoices', user: 'users', document: 'documents' };

  let searchQuery = '';
  let isLoading = false;
  let results: SearchResult[] = [];
  let selectedIndex = 0;
  let inputRef: HTMLInputElement;

  let error = '';
  let recent: string[] = loadRecent();
  let timer: ReturnType<typeof setTimeout>;
  let latest = 0;

  function loadRecent(): string[] {
    try {
      const saved = JSON.parse(localStorage.getItem(RECENT_KEY) ?? '[]');
      return Array.isArray(saved) ? saved.filter((term) => typeof term === 'string') : [];
    } catch {
      return [];
    }
  }

  function remember(term: string) {
    recent = [term, ...recent.filter((other) => other !== term)].slice(0, 5);
    localStorage.setItem(RECENT_KEY, JSON.stringify(recent));
  }

  /** Waits until typing stops. Answers to older searches are dropped. */
  function performSearch() {
    clearTimeout(timer);
    const query = searchQuery.trim();
    const request = ++latest;
    error = '';
    if (query.length < 2) {
      results = [];
      isLoading = false;
      return;
    }
    isLoading = true;
    timer = setTimeout(async () => {
      try {
        const found = await searchEverything(query);
        if (request !== latest) return;
        results = found;
        selectedIndex = 0;
      } catch (err) {
        if (request !== latest) return;
        results = [];
        error = errorMessage(err, t('The search failed'));
      }
      isLoading = false;
    }, 250);
  }

  onDestroy(() => clearTimeout(timer));

  function handleKeydown(event: KeyboardEvent) {
    switch (event.key) {
      case 'ArrowDown':
        event.preventDefault();
        selectedIndex = Math.min(selectedIndex + 1, results.length - 1);
        break;
      case 'ArrowUp':
        event.preventDefault();
        selectedIndex = Math.max(selectedIndex - 1, 0);
        break;
      case 'Enter':
        event.preventDefault();
        if (results[selectedIndex]) {
          selectResult(results[selectedIndex]);
        }
        break;
      case 'Escape':
        event.preventDefault();
        close();
        break;
    }
  }

  function selectResult(result: SearchResult) {
    remember(searchQuery.trim());
    goto(result.url);
    close();
  }

  function close() {
    clearTimeout(timer);
    latest++;
    isOpen = false;
    isLoading = false;
    searchQuery = '';
    results = [];
    error = '';
    dispatch('close');
  }

  function getTypeColor(type: string): string {
    const colors: Record<string, string> = {
      client: 'bg-blue-100 text-blue-800',
      product: 'bg-green-100 text-green-800',
      order: 'bg-purple-100 text-purple-800',
      invoice: 'bg-yellow-100 text-yellow-800',
      user: 'bg-pink-100 text-pink-800',
      document: 'bg-gray-100 text-gray-800'
    };
    return colors[type] || 'bg-gray-100 text-gray-800';
  }

  $: if (isOpen && inputRef) {
    setTimeout(() => inputRef.focus(), 100);
  }
</script>

{#if isOpen}
  <div
    class="fixed inset-0 z-50 flex items-start justify-center p-3 pt-[10vh]"
    transition:fade={{ duration: 200 }}
  >
    <!-- Backdrop -->
    <button
      type="button"
      class="absolute inset-0 bg-black/50 backdrop-blur-sm"
      on:click={close}
      aria-label={t('Close global search')}
    ></button>

    <!-- Search Modal -->
    <div
      class="relative w-full max-w-2xl bg-white dark:bg-gray-900 rounded-xl shadow-2xl overflow-hidden"
      transition:fly={{ y: -20, duration: 300 }}
      use:clickOutside={close}
    >
      <!-- Search Input -->
      <div class="flex items-center border-b border-gray-200 dark:border-gray-700 px-4">
        <svg class="w-5 h-5 text-gray-400" fill="none" stroke="currentColor" viewBox="0 0 24 24">
          <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M21 21l-6-6m2-5a7 7 0 11-14 0 7 7 0 0114 0z" />
        </svg>
        
        <input
          bind:this={inputRef}
          type="text"
          class="flex-1 px-4 py-4 text-lg bg-transparent border-none outline-none text-gray-900 dark:text-gray-100 placeholder-gray-400"
          {placeholder}
          bind:value={searchQuery}
          on:input={performSearch}
          on:keydown={handleKeydown}
        />
        
        {#if isLoading}
          <svg class="w-5 h-5 text-gray-400 animate-spin" fill="none" viewBox="0 0 24 24">
            <circle class="opacity-25" cx="12" cy="12" r="10" stroke="currentColor" stroke-width="4" />
            <path class="opacity-75" fill="currentColor" d="M4 12a8 8 0 018-8V0C5.373 0 0 5.373 0 12h4zm2 5.291A7.962 7.962 0 014 12H0c0 3.042 1.135 5.824 3 7.938l3-2.647z" />
          </svg>
        {:else if searchQuery}
          <button
            class="p-1 rounded hover:bg-gray-100 dark:hover:bg-gray-800"
            on:click={() => { searchQuery = ''; performSearch(); inputRef.focus(); }}
            aria-label={t('Clear search')}
          >
            <svg class="w-5 h-5 text-gray-400" fill="none" stroke="currentColor" viewBox="0 0 24 24">
              <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M6 18L18 6M6 6l12 12" />
            </svg>
          </button>
        {/if}
        
        <div class="ml-2 px-2 py-1 text-xs text-gray-400 border border-gray-200 dark:border-gray-700 rounded">
          {t('ESC')}
        </div>
      </div>

      <!-- Results -->
      <div class="max-h-[60vh] overflow-y-auto">
        {#if results.length > 0}
          <div class="py-2">
            <div class="px-4 py-2 text-xs font-medium text-gray-500 ">
              {plural(results.length, '{0} result', '{0} results')}
            </div>
            
            {#each results as result, index}
              <button
                class={cn(
                  'w-full px-4 py-3 flex items-center gap-3 text-left transition-colors',
                  'hover:bg-gray-50 dark:hover:bg-gray-800',
                  index === selectedIndex && 'bg-gray-50 dark:bg-gray-800'
                )}
                on:click={() => selectResult(result)}
                on:mouseenter={() => selectedIndex = index}
              >
                <Icon name={icons[result.type]} class="text-gray-500" />
                
                <div class="flex-1 min-w-0">
                  <div class="font-medium text-gray-900 dark:text-gray-100 truncate">
                    {result.title}
                  </div>
                  {#if result.subtitle}
                    <div class="text-sm text-gray-500 truncate">
                      {result.subtitle}
                    </div>
                  {/if}
                </div>
                
                <span class={cn(
                  'px-2 py-1 text-xs font-medium rounded-full capitalize',
                  getTypeColor(result.type)
                )}>
                  {value(result.type)}
                </span>
              </button>
            {/each}
          </div>
        {:else if error}
          <div class="py-12 text-center text-red-600" role="alert">{error}</div>
        {:else if searchQuery.trim().length >= 2 && !isLoading}
          <div class="py-12 text-center text-gray-500">
            <svg class="w-12 h-12 mx-auto mb-3 text-gray-300" fill="none" stroke="currentColor" viewBox="0 0 24 24">
              <path stroke-linecap="round" stroke-linejoin="round" stroke-width="1.5" d="M21 21l-6-6m2-5a7 7 0 11-14 0 7 7 0 0114 0z" />
            </svg>
            <p>{t('No results found for "{0}"', searchQuery)}</p>
          </div>
        {:else}
          <div class="py-6 px-4">
            {#if recent.length}
            <div class="text-xs font-medium text-gray-500  mb-3">
              {t('Recent searches')}
            </div>
            <div class="flex flex-wrap gap-2">
              {#each recent as term}
                <button
                  class="px-3 py-1.5 text-sm bg-gray-100 dark:bg-gray-800 rounded-lg hover:bg-gray-200 dark:hover:bg-gray-700 transition-colors"
                  on:click={() => { searchQuery = term; performSearch(); }}
                >
                  {term}
                </button>
              {/each}
            </div>
            {/if}

            <div class="mt-6 text-xs font-medium text-gray-500  mb-3">
              {t('Keyboard shortcuts')}
            </div>
            
            <div class="space-y-2 text-sm text-gray-600 dark:text-gray-400">
              <div class="flex justify-between">
                <span>{t('Navigate')}</span>
                <span class="font-mono">↑ ↓</span>
              </div>
              <div class="flex justify-between">
                <span>{t('Select')}</span>
                <span class="font-mono">{t('Enter')}</span>
              </div>
              <div class="flex justify-between">
                <span>{t('Close')}</span>
                <span class="font-mono">{t('ESC')}</span>
              </div>
            </div>
          </div>
        {/if}
      </div>
    </div>
  </div>
{/if}
