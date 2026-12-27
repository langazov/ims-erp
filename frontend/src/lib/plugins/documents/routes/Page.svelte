<script lang="ts">
  import { locale, t, value } from '$lib/i18n';
  import { formatFileSize, statusOptions, statusVariant, typeIcon, typeLabel, typeOptions } from '$lib/plugins/documents/format';
  import { errorMessage } from '$lib/shared/api';
  import { goto } from '$lib/router';
  import { onMount } from 'svelte';
  import Button from '$lib/shared/components/forms/Button.svelte';
  import Input from '$lib/shared/components/forms/Input.svelte';
  import Select from '$lib/shared/components/forms/Select.svelte';
  import Card from '$lib/shared/components/layout/Card.svelte';
  import Table from '$lib/shared/components/data/Table.svelte';
  import Badge from '$lib/shared/components/display/Badge.svelte';
  import Spinner from '$lib/shared/components/display/Spinner.svelte';
  import Alert from '$lib/shared/components/display/Alert.svelte';
  import Modal from '$lib/shared/components/layout/Modal.svelte';
  import Pagination from '$lib/shared/components/data/Pagination.svelte';
  import { getDocuments, deleteDocument, downloadDocument } from '$lib/shared/api/documents';
  import type { Document, DocumentFilter } from '$lib/shared/api/documents';
  import { latest } from '$lib/shared/utils/latest';

  const newest = latest();

  let documents: Document[] = [];
  let loading = true;
  let error: string | null = null;
  let searchQuery = '';
  let typeFilter: string = '';
  let statusFilter: string = '';
  let currentPage = 1;
  let totalPages = 1;
  let totalItems = 0;
  let pageSize = 10;
  let deleteDocumentId: string | null = null;

  const typeFilters = [{ value: '', label: t('All Types') }, ...typeOptions];
  const statusFilters = [{ value: '', label: t('All Statuses') }, ...statusOptions];

  const columns = [
    { key: 'name', label: t('Name'), sortable: true },
    { key: 'type', label: t('Type'), sortable: true },
    { key: 'size', label: t('Size'), sortable: true },
    { key: 'status', label: t('Status'), sortable: true },
    { key: 'uploadedBy', label: t('Uploaded By'), sortable: true },
    { key: 'createdAt', label: t('Date'), sortable: true },
    { key: 'actions', label: t('Actions'), sortable: false }
  ];


  function formatDate(date: string): string {
    return new Date(date).toLocaleDateString(locale, {
      month: 'short',
      day: 'numeric',
      year: 'numeric',
      hour: '2-digit',
      minute: '2-digit'
    });
  }

  async function loadDocuments() {
    loading = true;
    error = null;
    try {
      const filter: DocumentFilter = { page: currentPage, pageSize };
      if (searchQuery) filter.search = searchQuery;
      if (typeFilter) filter.type = typeFilter as DocumentFilter['type'];
      if (statusFilter) filter.status = statusFilter as DocumentFilter['status'];
      const response = await newest(getDocuments(filter));
      documents = response.data;
      totalItems = response.total;
      totalPages = response.totalPages;
    } catch (err) {
      error = err instanceof Error ? err.message : t('Failed to load documents');
    } finally {
      loading = false;
    }
  }

  function handleSearch() {
    currentPage = 1;
    loadDocuments();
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

  async function handleDelete(document: Document, event: Event) {
    event.stopPropagation();
    deleteDocumentId = document.id;
  }

  async function confirmDelete() {
    if (!deleteDocumentId) return;
    try {
      await deleteDocument(deleteDocumentId);
      await loadDocuments();
    } catch (err) {
      error = errorMessage(err, t('Failed to delete document'));
    } finally {
      deleteDocumentId = null;
    }
  }

  function handlePageChange(newPage: number) {
    currentPage = newPage;
    loadDocuments();
  }


  onMount(() => {
    loadDocuments();
  });
</script>

<svelte:head>
  <title>{t('Documents')} | ERP System</title>
</svelte:head>

<div class="page-container">
  <div class="page-header">
    <div class="header-content">
      <h1 class="page-title">{t('Documents')}</h1>
      <p class="page-description">{t('Manage and organize your documents')}</p>
    </div>
    <div class="header-actions">
      <Button variant="secondary" on:click={() => goto('/documents/search')}>
        {t('Advanced Search')}
      </Button>
      <Button needs="document:write" variant="primary" on:click={() => goto('/documents/upload')}>
        {t('Upload Document')}
      </Button>
    </div>
  </div>

  {#if error}
    <Alert variant="error" dismissible on:dismiss={() => error = null}>
      {error}
    </Alert>
  {/if}

  <Card>
    <div class="filters">
      <div class="filter-row">
        <div class="filter-item search-filter">
          <Input
            id="search"
            label={t('Search')}
            type="search"
            placeholder={t('Search documents...')}
            bind:value={searchQuery}
            on:keydown={(e) => e.key === 'Enter' && handleSearch()}
          />
        </div>
        <div class="filter-item">
          <Select
            id="type"
            label={t('Type')}
            options={typeFilters}
            bind:value={typeFilter}
            on:change={() => handleSearch()}
          />
        </div>
        <div class="filter-item">
          <Select
            id="status"
            label={t('Status')}
            options={statusFilters}
            bind:value={statusFilter}
            on:change={() => handleSearch()}
          />
        </div>
        <div class="filter-item">
          <Button variant="secondary" on:click={handleSearch}>
            {t('Search')}
          </Button>
        </div>
      </div>
    </div>

    {#if loading}
      <div class="loading-container">
        <Spinner size="lg" />
        <p>{t('Loading documents...')}</p>
      </div>
    {:else if documents.length === 0}
      <div class="empty-container">
        <svg class="w-16 h-16 text-gray-300 mb-4" fill="none" stroke="currentColor" viewBox="0 0 24 24">
          <path stroke-linecap="round" stroke-linejoin="round" stroke-width="1.5" d="M9 12h6m-6 4h6m2 5H7a2 2 0 01-2-2V5a2 2 0 012-2h5.586a1 1 0 01.707.293l5.414 5.414a1 1 0 01.293.707V19a2 2 0 01-2 2z" />
        </svg>
        <p class="text-gray-500 mb-4">{t('No documents found')}</p>
        <Button needs="document:write" variant="primary" on:click={() => goto('/documents/upload')}>
          {t('Upload Your First Document')}
        </Button>
      </div>
    {:else}
      <Table {columns}>
        <tbody>
          {#each documents as document}
            <tr on:click={() => handleRowClick(document)} class="clickable-row">
              <td>
                <div class="flex items-center gap-3">
                  <span class="text-2xl">{typeIcon(document.type)}</span>
                  <div>
                    <div class="font-medium">{document.name}</div>
                    {#if document.tags.length > 0}
                      <div class="flex gap-1 mt-1">
                        {#each document.tags.slice(0, 3) as tag}
                          <span class="text-xs px-2 py-0.5 bg-gray-100 rounded-full text-gray-600">{tag}</span>
                        {/each}
                        {#if document.tags.length > 3}
                          <span class="text-xs text-gray-400">+{document.tags.length - 3}</span>
                        {/if}
                      </div>
                    {/if}
                  </div>
                </div>
              </td>
              <td>{typeLabel(document.type)}</td>
              <td>{formatFileSize(document.size)}</td>
              <td>
                <Badge variant={statusVariant(document.status)}>
                  {value(document.status)}
                </Badge>
              </td>
              <td>{document.uploadedBy}</td>
              <td class="text-sm text-gray-500">{formatDate(document.createdAt)}</td>
              <td>
                <div class="actions-cell">
                  <Button variant="ghost" size="sm" on:click={(e) => handleDownload(document, e)}>
                    {t('Download')}
                  </Button>
                  <Button needs="document:delete" variant="ghost" size="sm" on:click={(e) => handleDelete(document, e)}>
                    {t('Delete')}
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

{#if deleteDocumentId}
  <Modal
    open={true}
    title={t('Delete Document')}
    size="sm"
  >
    <p>{t('Are you sure you want to delete this document? This action cannot be undone.')}</p>
    
    <svelte:fragment slot="footer" let:close>
      <Button variant="secondary" on:click={() => { close(); deleteDocumentId = null; }}>{t('Cancel')}</Button>
      <Button variant="danger" on:click={confirmDelete}>{t('Delete')}</Button>
    </svelte:fragment>
  </Modal>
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

  .filters {
    margin-bottom: 1rem;
  }

  .filter-row {
    display: flex;
    gap: 0.75rem;
    flex-wrap: wrap;
  }

  .filter-item {
    flex: 1;
    min-width: 200px;
  }

  .search-filter {
    flex: 2;
    min-width: 300px;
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
</style>
