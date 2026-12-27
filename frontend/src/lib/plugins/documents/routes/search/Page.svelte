<script lang="ts">
  import { locale, t, value } from '$lib/i18n';
  import { excerpt, statusOptions, statusVariant, typeIcon, typeLabel, typeOptions } from '$lib/plugins/documents/format';
  import Marked from '$lib/plugins/documents/components/Marked.svelte';
  import { loadAll, saveFile, toCsv } from '$lib/shared/utils/files';
  import { downloadDocument, searchDocuments, type Document, type DocumentStatus, type DocumentType } from '$lib/shared/api/documents';
  import { errorMessage } from '$lib/shared/api';
  import { onMount } from 'svelte';
  import { goto } from '$lib/router';
  import Button from '$lib/shared/components/forms/Button.svelte';
  import Input from '$lib/shared/components/forms/Input.svelte';
  import Select from '$lib/shared/components/forms/Select.svelte';
  import DatePicker from '$lib/shared/components/forms/DatePicker.svelte';
  import Card from '$lib/shared/components/layout/Card.svelte';
  import Table from '$lib/shared/components/data/Table.svelte';
  import Badge from '$lib/shared/components/display/Badge.svelte';
  import Spinner from '$lib/shared/components/display/Spinner.svelte';
  import Alert from '$lib/shared/components/display/Alert.svelte';
  import Chip from '$lib/shared/components/display/Chip.svelte';
  import Pagination from '$lib/shared/components/data/Pagination.svelte';
  import { cn } from '$lib/shared/utils/helpers';

  interface SavedSearch {
    id: string;
    name: string;
    filters: SearchFilters;
    createdAt: string;
  }

  interface SearchFilters {
    query: string;
    type: string;
    status: string;
    uploader: string;
    dateFrom: string;
    dateTo: string;
    tags: string[];
    hasText: '' | 'true' | 'false';
  }

  let documents: Document[] = [];
  let loading = false;
  let latest = 0;
  let error: string | null = null;
  let showFilters = false;
  let savedSearches: SavedSearch[] = [];
  let savedLoaded = false;
  let showSaveSearchModal = false;
  let newSearchName = '';
  let exporting = false;
  
  // Pagination
  let currentPage = 1;
  let totalPages = 1;
  let totalItems = 0;
  let pageSize = 10;

  // Filters
  const emptyFilters = (): SearchFilters => ({
    query: '',
    type: '',
    status: '',
    uploader: '',
    dateFrom: '',
    dateTo: '',
    tags: [],
    hasText: ''
  });
  let filters = emptyFilters();

  let currentTag = '';
  $: hasActiveFilters = Boolean(filters.type || filters.status || filters.uploader || filters.dateFrom || filters.dateTo || filters.tags.length || filters.hasText);
  let searchHighlight = '';

  const typeFilters = [{ value: '', label: t('All Types') }, ...typeOptions];
  const statusFilters = [{ value: '', label: t('All Statuses') }, ...statusOptions];
  const textOptions = [
    { value: '', label: t('Any') },
    { value: 'true', label: t('Has text') },
    { value: 'false', label: t('No text') }
  ];

  const columns = [
    { key: 'name', label: t('Name'), sortable: true },
    { key: 'type', label: t('Type'), sortable: true },
    { key: 'status', label: t('Status'), sortable: true },
    { key: 'uploadedBy', label: t('Uploaded By'), sortable: true },
    { key: 'createdAt', label: t('Date'), sortable: true },
    { key: 'actions', label: t('Actions'), sortable: false }
  ];


  function formatDate(date: string): string {
    return new Date(date).toLocaleDateString(locale, {
      month: 'short',
      day: 'numeric',
      year: 'numeric'
    });
  }


  function addTag() {
    const trimmed = currentTag.trim().toLowerCase();
    if (trimmed && !filters.tags.includes(trimmed)) {
      filters.tags = [...filters.tags, trimmed];
    }
    currentTag = '';
  }

  function removeTag(tag: string) {
    filters.tags = filters.tags.filter((t) => t !== tag);
    performSearch();
  }

  function handleTagKeydown(event: KeyboardEvent) {
    if (event.key === 'Enter') {
      event.preventDefault();
      addTag();
    } else if (event.key === 'Backspace' && !currentTag && filters.tags.length > 0) {
      filters.tags = filters.tags.slice(0, -1);
    }
  }


  function clearFilters() {
    filters = { ...emptyFilters(), query: filters.query };
    currentTag = '';
    performSearch();
  }

  async function find(page: number, size: number) {
    return searchDocuments(filters.query.trim(), {
      type: (filters.type || undefined) as DocumentType | undefined,
      status: (filters.status || undefined) as DocumentStatus | undefined,
      uploadedBy: filters.uploader.trim() || undefined,
      dateFrom: filters.dateFrom || undefined,
      dateTo: filters.dateTo || undefined,
      tags: filters.tags.join(',') || undefined,
      hasText: filters.hasText ? filters.hasText === 'true' : undefined,
      page,
      pageSize: size
    });
  }

  async function performSearch(page = 1) {
    const request = ++latest;
    loading = true;
    error = null;
    currentPage = page;
    searchHighlight = filters.query;
    try {
      const result = await find(page, pageSize);
      if (request !== latest) return;
      documents = result.data;
      totalItems = result.total;
      totalPages = result.totalPages;
    } catch (err) {
      if (request === latest) error = errorMessage(err, t('Failed to search documents'));
    } finally {
      if (request === latest) loading = false;
    }
  }

  function handleSearchInput(event: KeyboardEvent) {
    if (event.key === 'Enter') {
      performSearch();
    }
  }

  function handlePageChange(newPage: number) {
    performSearch(newPage);
  }

  function handleRowClick(document: Document) {
    goto(`/documents/${document.id}`);
  }

  async function handleDownload(document: Document, event: Event) {
    event.stopPropagation();
    try {
      await downloadDocument(document.id);
    } catch (err) {
      error = errorMessage(err, t('Failed to download the document'));
    }
  }

  async function exportResults() {
    exporting = true;
    try {
      const found = await loadAll(find);
      const rows = found.map((d) => [d.name, typeLabel(d.type), d.size, d.status, d.uploadedBy, d.createdAt, d.tags.join(', ')]);
      saveFile(`documents-${new Date().toISOString().slice(0, 10)}.csv`, toCsv([[t('Name'), t('Type'), t('Size (bytes)'), t('Status'), t('Uploaded By'), t('Date'), t('Tags')], ...rows]), 'text/csv;charset=utf-8');
    } catch (err) {
      error = errorMessage(err, t('Failed to export the results'));
    } finally {
      exporting = false;
    }
  }

  function saveSearch() {
    if (!newSearchName.trim()) return;
    
    const newSearch: SavedSearch = {
      id: crypto.randomUUID(),
      name: newSearchName,
      filters: { ...filters, tags: [...filters.tags] },
      createdAt: new Date().toISOString()
    };
    
    savedSearches = [...savedSearches, newSearch];
    newSearchName = '';
    showSaveSearchModal = false;
  }

  function loadSavedSearch(search: SavedSearch) {
    filters = { ...emptyFilters(), ...search.filters };
    performSearch();
  }

  function deleteSavedSearch(id: string) {
    savedSearches = savedSearches.filter(s => s.id !== id);
  }

  onMount(() => {
    // Load saved searches from localStorage
    const saved = localStorage.getItem('documentSavedSearches');
    if (saved) {
      try {
        savedSearches = JSON.parse(saved);
      } catch {
        savedSearches = [];
      }
    }
    savedLoaded = true;
    performSearch();
  });

  $: if (savedLoaded) localStorage.setItem('documentSavedSearches', JSON.stringify(savedSearches));
</script>

<svelte:head>
  <title>{t('Search Documents')} | ERP System</title>
</svelte:head>

<div class="page-container">
  <div class="page-header">
    <div class="header-content">
      <h1 class="page-title">{t('Search Documents')}</h1>
      <p class="page-description">{t('Advanced search across all your documents')}</p>
    </div>
    <div class="header-actions">
      <Button variant="secondary" on:click={() => showSaveSearchModal = true} disabled={!hasActiveFilters && !filters.query}>
        <svg class="w-4 h-4 mr-2" fill="none" stroke="currentColor" viewBox="0 0 24 24">
          <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M5 5a2 2 0 012-2h10a2 2 0 012 2v16l-7-3.5L5 21V5z" />
        </svg>
        {t('Save Search')}
      </Button>
      <Button variant="secondary" on:click={exportResults} loading={exporting} disabled={documents.length === 0 || exporting}>
        <svg class="w-4 h-4 mr-2" fill="none" stroke="currentColor" viewBox="0 0 24 24">
          <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M4 16v1a3 3 0 003 3h10a3 3 0 003-3v-1m-4-4l-4 4m0 0l-4-4m4 4V4" />
        </svg>
        {t('Export')}
      </Button>
    </div>
  </div>

  {#if error}
    <Alert variant="error" dismissible on:dismiss={() => error = null} class="mb-4">
      {error}
    </Alert>
  {/if}

  <!-- Search Bar -->
  <Card class="search-card">
    <div class="search-bar">
      <div class="search-input-wrapper">
        <svg class="search-icon" fill="none" stroke="currentColor" viewBox="0 0 24 24">
          <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M21 21l-6-6m2-5a7 7 0 11-14 0 7 7 0 0114 0z" />
        </svg>
        <input
          type="search"
          class="search-input"
          placeholder={t('Search by name, description, or content...')}
          bind:value={filters.query}
          on:keydown={handleSearchInput}
        />
      </div>
      <Button variant="primary" on:click={() => performSearch()} loading={loading}>
        {t('Search')}
      </Button>
      <Button 
        variant="secondary" 
        on:click={() => showFilters = !showFilters}
        class={cn('filter-toggle', hasActiveFilters && 'has-filters')}
      >
        <svg class="w-4 h-4 mr-2" fill="none" stroke="currentColor" viewBox="0 0 24 24">
          <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M3 4a1 1 0 011-1h16a1 1 0 011 1v2.586a1 1 0 01-.293.707l-6.414 6.414a1 1 0 00-.293.707V17l-4 4v-6.586a1 1 0 00-.293-.707L3.293 7.293A1 1 0 013 6.586V4z" />
        </svg>
        {t('Filters')}
        {#if hasActiveFilters}
          <span class="filter-badge">!</span>
        {/if}
      </Button>
    </div>

    <!-- Advanced Filters -->
    {#if showFilters}
      <div class="advanced-filters">
        <div class="filter-grid">
          <div class="filter-group">
            <Select
              id="type-filter"
              label={t('Document Type')}
              options={typeFilters}
              bind:value={filters.type}
            />
          </div>
          <div class="filter-group">
            <Select
              id="status-filter"
              label={t('Status')}
              options={statusFilters}
              bind:value={filters.status}
            />
          </div>
          <div class="filter-group">
            <Input
              id="uploader-filter"
              label={t('Uploaded By')}
              type="email"
              placeholder={t('Email address')}
              bind:value={filters.uploader}
            />
          </div>
          <div class="filter-group">
            <Select
              id="text-filter"
              label={t('Recognised text')}
              options={textOptions}
              bind:value={filters.hasText}
            />
          </div>
        </div>

        <div class="date-filters">
          <div class="filter-group">
            <DatePicker
              id="date-from"
              label={t('From Date')}
              bind:value={filters.dateFrom}
            />
          </div>
          <div class="filter-group">
            <DatePicker
              id="date-to"
              label={t('To Date')}
              bind:value={filters.dateTo}
            />
          </div>
        </div>

        <div class="tags-filter">
          <label class="filter-label">{t('Tags')}</label>
          <div class="tags-input-container">
            {#each filters.tags as tag}
              <Chip variant="primary" size="md" removable on:click={() => removeTag(tag)}>
                {tag}
              </Chip>
            {/each}
            <input
              type="text"
              class="tags-input"
              placeholder={filters.tags.length === 0 ? t('Add tags to filter...') : ''}
              bind:value={currentTag}
              on:keydown={handleTagKeydown}
              on:blur={addTag}
            />
          </div>
        </div>

        <div class="filter-actions">
          <Button variant="ghost" size="sm" on:click={clearFilters}>
            {t('Clear All Filters')}
          </Button>
          <Button variant="primary" size="sm" on:click={() => performSearch()}>
            {t('Apply Filters')}
          </Button>
        </div>
      </div>
    {/if}
  </Card>

  <!-- Saved Searches -->
  {#if savedSearches.length > 0}
    <div class="saved-searches">
      <span class="saved-label">{t('Saved Searches:')}</span>
      {#each savedSearches as search}
        <div class="saved-search-chip">
          <button class="saved-search-btn" on:click={() => loadSavedSearch(search)}>
            {search.name}
          </button>
          <button class="remove-saved-btn" on:click={() => deleteSavedSearch(search.id)}>
            <svg class="w-3 h-3" fill="none" stroke="currentColor" viewBox="0 0 24 24">
              <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M6 18L18 6M6 6l12 12" />
            </svg>
          </button>
        </div>
      {/each}
    </div>
  {/if}

  <!-- Active Filters Display -->
  {#if hasActiveFilters}
    <div class="active-filters">
      <span class="active-label">{t('Active Filters:')}</span>
      {#if filters.type}
        <Chip variant="info" size="sm" removable on:click={() => { filters.type = ''; performSearch(); }}>
          {t('Type: {0}', typeLabel(filters.type))}
        </Chip>
      {/if}
      {#if filters.status}
        <Chip variant="info" size="sm" removable on:click={() => { filters.status = ''; performSearch(); }}>
          {t('Status: {0}', value(filters.status))}
        </Chip>
      {/if}
      {#if filters.uploader}
        <Chip variant="info" size="sm" removable on:click={() => { filters.uploader = ''; performSearch(); }}>
          {t('Uploader: {0}', filters.uploader)}
        </Chip>
      {/if}
      {#if filters.dateFrom}
        <Chip variant="info" size="sm" removable on:click={() => { filters.dateFrom = ''; performSearch(); }}>
          {t('From: {0}', formatDate(filters.dateFrom))}
        </Chip>
      {/if}
      {#if filters.dateTo}
        <Chip variant="info" size="sm" removable on:click={() => { filters.dateTo = ''; performSearch(); }}>
          {t('To: {0}', formatDate(filters.dateTo))}
        </Chip>
      {/if}
      {#each filters.tags as tag}
        <Chip variant="info" size="sm" removable on:click={() => removeTag(tag)}>
          {t('Tag: {0}', tag)}
        </Chip>
      {/each}
    </div>
  {/if}

  <!-- Results -->
  <Card class="results-card">
    <div class="results-header">
      <h2 class="results-title">
        {t('Search Results')}
        <span class="results-count">{t('({0} found)', totalItems)}</span>
      </h2>
    </div>

    {#if loading}
      <div class="loading-container">
        <Spinner size="lg" />
        <p>{t('Searching documents...')}</p>
      </div>
    {:else if documents.length === 0}
      <div class="empty-container">
        <svg class="w-16 h-16 text-gray-300 mb-4" fill="none" stroke="currentColor" viewBox="0 0 24 24">
          <path stroke-linecap="round" stroke-linejoin="round" stroke-width="1.5" d="M21 21l-6-6m2-5a7 7 0 11-14 0 7 7 0 0114 0z" />
        </svg>
        <p class="text-gray-500 mb-2">{t('No documents found')}</p>
        <p class="text-gray-400 text-sm">{t('Try adjusting your search criteria')}</p>
      </div>
    {:else}
      <Table {columns}>
        <tbody>
          {#each documents as doc}
            <tr on:click={() => handleRowClick(doc)} class="clickable-row">
              <td>
                <div class="flex items-center gap-3">
                  <span class="text-2xl">{typeIcon(doc.type)}</span>
                  <div>
                    <div class="font-medium">
                      <Marked text={doc.name} query={searchHighlight} />
                    </div>
                    {#if doc.tags.length > 0}
                      <div class="flex gap-1 mt-1">
                        {#each doc.tags.slice(0, 3) as tag}
                          <span class="text-xs px-2 py-0.5 bg-gray-100 rounded-full text-gray-600">{tag}</span>
                        {/each}
                        {#if doc.tags.length > 3}
                          <span class="text-xs text-gray-400">+{doc.tags.length - 3}</span>
                        {/if}
                      </div>
                    {/if}
                    {#if excerpt(doc, searchHighlight)}
                      <p class="text-xs text-gray-500 mt-1">
                        <Marked text={excerpt(doc, searchHighlight)} query={searchHighlight} />
                      </p>
                    {/if}
                  </div>
                </div>
              </td>
              <td>{typeLabel(doc.type)}</td>
              <td>
                <Badge variant={statusVariant(doc.status)}>
                  {value(doc.status)}
                </Badge>
              </td>
              <td>{doc.uploadedBy}</td>
              <td class="text-sm text-gray-500">{formatDate(doc.createdAt)}</td>
              <td>
                <div class="actions-cell">
                  <Button variant="ghost" size="sm" on:click={(e) => handleDownload(doc, e)}>
                    {t('Download')}
                  </Button>
                </div>
              </td>
            </tr>
          {/each}
        </tbody>
      </Table>

      <Pagination
        {currentPage}
        {totalPages}
        {totalItems}
        bind:pageSize
        on:pageChange={(e) => handlePageChange(e.detail)}
      />
    {/if}
  </Card>
</div>

<!-- Save Search Modal -->
{#if showSaveSearchModal}
  <div class="modal-overlay" on:click={() => showSaveSearchModal = false}>
    <div class="modal-content" on:click|stopPropagation>
      <div class="modal-header">
        <h3 class="modal-title">{t('Save Search')}</h3>
        <button class="modal-close" on:click={() => showSaveSearchModal = false}>
          <svg class="w-5 h-5" fill="none" stroke="currentColor" viewBox="0 0 24 24">
            <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M6 18L18 6M6 6l12 12" />
          </svg>
        </button>
      </div>
      <div class="modal-body">
        <Input
          id="search-name"
          label={t('Search Name')}
          type="text"
          placeholder={t('e.g., Q1 Invoices')}
          bind:value={newSearchName}
          required
        />
      </div>
      <div class="modal-footer">
        <Button variant="secondary" on:click={() => showSaveSearchModal = false}>
          {t('Cancel')}
        </Button>
        <Button variant="primary" on:click={saveSearch} disabled={!newSearchName.trim()}>
          {t('Save')}
        </Button>
      </div>
    </div>
  </div>
{/if}

<style>
  .page-container {
    padding: 1.5rem;
    max-width: 1400px;
    margin: 0 auto;
  }

  .page-header {
    display: flex;
    justify-content: space-between;
    align-items: flex-start;
    margin-bottom: 1.5rem;
    gap: 1rem;
  }

  .page-title {
    font-size: 1.875rem;
    font-weight: 700;
    color: var(--color-gray-900);
    margin: 0;
  }

  .page-description {
    color: var(--color-gray-500);
    margin-top: 0.25rem;
  }

  .header-actions {
    display: flex;
    gap: 0.5rem;
    flex-wrap: wrap;
  }

  :global(.search-card) {
    padding: 1.25rem;
    margin-bottom: 1rem;
  }

  .search-bar {
    display: flex;
    gap: 0.75rem;
    align-items: flex-start;
  }

  .search-input-wrapper {
    flex: 1;
    position: relative;
  }

  .search-icon {
    position: absolute;
    left: 1rem;
    top: 50%;
    transform: translateY(-50%);
    width: 1.25rem;
    height: 1.25rem;
    color: var(--color-gray-400);
  }

  .search-input {
    width: 100%;
    padding: 0.625rem 1rem 0.625rem 2.75rem;
    border: 1px solid var(--color-gray-300);
    border-radius: 0.5rem;
    font-size: 0.9375rem;
    background-color: white;
    transition: all 0.15s ease;
  }

  .search-input:focus {
    outline: none;
    border-color: var(--color-primary-500);
    box-shadow: 0 0 0 3px var(--color-primary-100);
  }

  :global(.filter-toggle) {
    position: relative;
  }

  :global(.filter-toggle.has-filters) {
    border-color: var(--color-primary-500);
    color: var(--color-primary-600);
  }

  .filter-badge {
    position: absolute;
    top: -4px;
    right: -4px;
    width: 16px;
    height: 16px;
    background-color: var(--color-primary-500);
    color: white;
    border-radius: 50%;
    font-size: 10px;
    font-weight: 600;
    display: flex;
    align-items: center;
    justify-content: center;
  }

  .advanced-filters {
    margin-top: 1.25rem;
    padding-top: 1.25rem;
    border-top: 1px solid var(--color-gray-200);
  }

  .filter-grid {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(200px, 1fr));
    gap: 1rem;
    margin-bottom: 1rem;
  }

  .date-filters {
    display: grid;
    grid-template-columns: repeat(2, 1fr);
    gap: 1rem;
    margin-bottom: 1rem;
  }

  .tags-filter {
    margin-bottom: 1rem;
  }

  .filter-label {
    display: block;
    font-size: 0.875rem;
    font-weight: 500;
    color: var(--color-gray-700);
    margin-bottom: 0.5rem;
  }

  .tags-input-container {
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem;
    padding: 0.5rem;
    border: 1px solid var(--color-gray-300);
    border-radius: 0.5rem;
    background-color: white;
    min-height: 2.75rem;
  }

  .tags-input-container:focus-within {
    border-color: var(--color-primary-500);
    box-shadow: 0 0 0 2px var(--color-primary-100);
  }

  .tags-input {
    flex: 1;
    min-width: 100px;
    border: none;
    background: none;
    font-size: 0.875rem;
    color: var(--color-gray-900);
    outline: none;
  }

  .tags-input::placeholder {
    color: var(--color-gray-400);
  }

  .filter-actions {
    display: flex;
    justify-content: flex-end;
    gap: 0.5rem;
  }

  .saved-searches {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.5rem;
    margin-bottom: 1rem;
  }

  .saved-label {
    font-size: 0.875rem;
    font-weight: 500;
    color: var(--color-gray-600);
  }

  .saved-search-chip {
    display: flex;
    align-items: center;
    background-color: var(--color-gray-100);
    border-radius: 9999px;
    overflow: hidden;
  }

  .saved-search-btn {
    padding: 0.25rem 0.75rem;
    font-size: 0.875rem;
    color: var(--color-gray-700);
    background: none;
    border: none;
    cursor: pointer;
    transition: all 0.15s ease;
  }

  .saved-search-btn:hover {
    background-color: var(--color-gray-200);
    color: var(--color-gray-900);
  }

  .remove-saved-btn {
    padding: 0.25rem;
    color: var(--color-gray-400);
    background: none;
    border: none;
    border-left: 1px solid var(--color-gray-200);
    cursor: pointer;
    transition: all 0.15s ease;
  }

  .remove-saved-btn:hover {
    color: var(--color-red-500);
    background-color: var(--color-red-50);
  }

  .active-filters {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.5rem;
    margin-bottom: 1rem;
  }

  .active-label {
    font-size: 0.875rem;
    font-weight: 500;
    color: var(--color-gray-600);
  }

  :global(.results-card) {
    padding: 1.25rem;
  }

  .results-header {
    margin-bottom: 1rem;
  }

  .results-title {
    font-size: 1.125rem;
    font-weight: 600;
    color: var(--color-gray-900);
    margin: 0;
  }

  .results-count {
    font-weight: 400;
    color: var(--color-gray-500);
    font-size: 0.875rem;
  }

  .loading-container,
  .empty-container {
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    padding: 3rem;
    gap: 1rem;
    color: var(--color-gray-500);
  }

  .clickable-row {
    cursor: pointer;
  }

  .clickable-row:hover {
    background-color: var(--color-gray-50);
  }

  .actions-cell {
    display: flex;
    gap: 0.5rem;
  }

  /* Modal Styles */
  .modal-overlay {
    position: fixed;
    inset: 0;
    background-color: rgba(0, 0, 0, 0.5);
    display: flex;
    align-items: center;
    justify-content: center;
    z-index: 50;
  }

  .modal-content {
    background-color: white;
    border-radius: 0.75rem;
    width: 100%;
    max-width: 400px;
    box-shadow: 0 25px 50px -12px rgba(0, 0, 0, 0.25);
  }

  .modal-header {
    display: flex;
    justify-content: space-between;
    align-items: center;
    padding: 1.25rem;
    border-bottom: 1px solid var(--color-gray-200);
  }

  .modal-title {
    font-size: 1.125rem;
    font-weight: 600;
    color: var(--color-gray-900);
    margin: 0;
  }

  .modal-close {
    padding: 0.25rem;
    color: var(--color-gray-400);
    background: none;
    border: none;
    cursor: pointer;
    border-radius: 0.25rem;
    transition: all 0.15s ease;
  }

  .modal-close:hover {
    color: var(--color-gray-600);
    background-color: var(--color-gray-100);
  }

  .modal-body {
    padding: 1.25rem;
  }

  .modal-footer {
    display: flex;
    justify-content: flex-end;
    gap: 0.5rem;
    padding: 1rem 1.25rem;
    border-top: 1px solid var(--color-gray-200);
  }

  :global(mark) {
    background-color: var(--color-yellow-200);
    color: var(--color-gray-900);
    padding: 0.125rem 0.25rem;
    border-radius: 0.125rem;
  }

  @media (max-width: 768px) {
    .page-header {
      flex-direction: column;
    }

    .search-bar {
      flex-wrap: wrap;
    }

    .search-input-wrapper {
      width: 100%;
    }

    .filter-grid {
      grid-template-columns: 1fr;
    }

    .date-filters {
      grid-template-columns: 1fr;
    }
  }
</style>
