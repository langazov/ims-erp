<script lang="ts">
  import { t, value } from '$lib/i18n';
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
  import { getWarehouses, deleteWarehouse } from '$lib/shared/api/warehouse';
  import type { Warehouse, WarehouseType, WarehouseStatus } from '$lib/shared/api/warehouse';
  import { latest } from '$lib/shared/utils/latest';

  const newest = latest();

  let warehouses: Warehouse[] = [];
  let loading = true;
  let error: string | null = null;
  let searchQuery = '';
  let statusFilter: string = '';
  let typeFilter: string = '';
  let currentPage = 1;
  let totalPages = 1;
  let totalItems = 0;
  let pageSize = 10;
  let showCreateModal = false;
  let deleteWarehouseId: string | null = null;

  const statusOptions = [
    { value: '', label: t('All Statuses') },
    { value: 'active', label: t('Active') },
    { value: 'inactive', label: t('Inactive') }
  ];

  const typeOptions = [
    { value: '', label: t('All Types') },
    { value: 'main', label: t('Main') },
    { value: 'distribution', label: t('Distribution') },
    { value: 'retail', label: t('Retail') },
    { value: 'virtual', label: t('Virtual') }
  ];

  const columns = [
    { key: 'code', label: t('Code'), sortable: true },
    { key: 'name', label: t('Name'), sortable: true },
    { key: 'type', label: t('Type'), sortable: true },
    { key: 'status', label: t('Status'), sortable: true },
    { key: 'capacity', label: t('Capacity'), sortable: true },
    { key: 'locationCount', label: t('Locations'), sortable: true },
    { key: 'actions', label: t('Actions'), sortable: false }
  ];

  function getStatusVariant(status: string): 'green' | 'gray' | 'yellow' | 'red' {
    switch (status) {
      case 'active': return 'green';
      case 'inactive': return 'gray';
      default: return 'gray';
    }
  }

  function getTypeLabel(type: string): string {
    const labels: Record<string, string> = {
      main: t('Main'),
      distribution: t('Distribution'),
      retail: t('Retail'),
      virtual: t('Virtual')
    };
    return labels[type] || type;
  }

  function getCapacityPercentage(warehouse: Warehouse): number {
    if (warehouse.capacity === 0) return 0;
    return Math.round((warehouse.utilizedCapacity / warehouse.capacity) * 100);
  }

  async function loadWarehouses() {
    loading = true;
    error = null;
    try {
      const filter: Record<string, string | number | undefined> = {
        page: currentPage,
        pageSize,
      };
      if (searchQuery) filter.search = searchQuery;
      if (statusFilter) filter.status = statusFilter;
      if (typeFilter) filter.type = typeFilter;
      const response = await newest(getWarehouses(filter as Parameters<typeof getWarehouses>[0]));
      warehouses = response.data;
      totalItems = response.total;
      totalPages = response.totalPages;
    } catch (err) {
      error = err instanceof Error ? err.message : t('Failed to load warehouses');
    } finally {
      loading = false;
    }
  }

  function handleSearch() {
    currentPage = 1;
    loadWarehouses();
  }

  function handleRowClick(warehouse: Warehouse) {
    goto(`/warehouse/${warehouse.id}`);
  }

  function handleEdit(warehouse: Warehouse, event: Event) {
    event.stopPropagation();
    goto(`/warehouse/${warehouse.id}/edit`);
  }

  async function handleDelete(warehouse: Warehouse, event: Event) {
    event.stopPropagation();
    deleteWarehouseId = warehouse.id;
  }

  async function confirmDelete() {
    if (!deleteWarehouseId) return;
    try {
      await deleteWarehouse(deleteWarehouseId);
      deleteWarehouseId = null;
      await loadWarehouses();
    } catch (err) {
      error = t('Failed to delete warehouse');
    }
  }

  function handlePageChange(newPage: number) {
    currentPage = newPage;
    loadWarehouses();
  }

  onMount(() => {
    loadWarehouses();
  });
</script>

<svelte:head>
  <title>{t('Warehouses')} | ERP System</title>
</svelte:head>

<div class="page-container">
  <div class="page-header">
    <div class="header-content">
      <h1 class="page-title">{t('Warehouses')}</h1>
      <p class="page-description">{t('Manage your warehouse locations and storage facilities')}</p>
    </div>
    <div class="header-actions">
      <Button variant="primary" on:click={() => showCreateModal = true}>
        {t('Add Warehouse')}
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
            placeholder={t('Search warehouses...')}
            bind:value={searchQuery}
            on:keydown={(e) => e.key === 'Enter' && handleSearch()}
          />
        </div>
        <div class="filter-item">
          <Select
            id="status"
            label={t('Status')}
            options={statusOptions}
            bind:value={statusFilter}
            on:change={() => handleSearch()}
          />
        </div>
        <div class="filter-item">
          <Select
            id="type"
            label={t('Type')}
            options={typeOptions}
            bind:value={typeFilter}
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
        <p>{t('Loading warehouses...')}</p>
      </div>
    {:else if warehouses.length === 0}
      <div class="empty-container">
        <svg class="w-16 h-16 text-gray-300 mb-4" fill="none" stroke="currentColor" viewBox="0 0 24 24">
          <path stroke-linecap="round" stroke-linejoin="round" stroke-width="1.5" d="M19 21V5a2 2 0 00-2-2H7a2 2 0 00-2 2v16m14 0h2m-2 0h-5m-9 0H3m2 0h5M9 7h1m-1 4h1m4-4h1m-1 4h1m-5 10v-5a1 1 0 011-1h2a1 1 0 011 1v5m-4 0h4" />
        </svg>
        <p class="text-gray-500 mb-4">{t('No warehouses found')}</p>
        <Button variant="primary" on:click={() => showCreateModal = true}>
          {t('Add Your First Warehouse')}
        </Button>
      </div>
    {:else}
      <Table {columns}>
        <tbody>
          {#each warehouses as warehouse}
            <tr on:click={() => handleRowClick(warehouse)} class="clickable-row">
              <td class="font-medium">{warehouse.code}</td>
              <td>{warehouse.name}</td>
              <td>{getTypeLabel(warehouse.type)}</td>
              <td>
                <Badge variant={getStatusVariant(warehouse.status)}>
                  {value(warehouse.status)}
                </Badge>
              </td>
              <td>
                <div class="flex items-center gap-2">
                  <div class="w-24 bg-gray-200 rounded-full h-2">
                    <div 
                      class="bg-primary-600 h-2 rounded-full" 
                      style="width: {getCapacityPercentage(warehouse)}%"
                    />
                  </div>
                  <span class="text-xs text-gray-500">
                    {getCapacityPercentage(warehouse)}%
                  </span>
                </div>
              </td>
              <td>{warehouse.locationCount}</td>
              <td>
                <div class="actions-cell">
                  <Button variant="ghost" size="sm" on:click={(e) => handleEdit(warehouse, e)}>
                    {t('Edit')}
                  </Button>
                  <Button variant="ghost" size="sm" on:click={(e) => handleDelete(warehouse, e)}>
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

<Modal
  bind:open={showCreateModal}
  title={t('Create Warehouse')}
  size="lg"
>
  <p class="text-gray-600">{t('Warehouse creation form will be implemented here.')}</p>
  
  <svelte:fragment slot="footer" let:close>
    <Button variant="secondary" on:click={close}>{t('Cancel')}</Button>
    <Button variant="primary" on:click={() => {
      showCreateModal = false;
      // Handle create
    }}>{t('Create')}</Button>
  </svelte:fragment>
</Modal>

{#if deleteWarehouseId}
  <Modal
    open={true}
    title={t('Delete Warehouse')}
    size="sm"
  >
    <p>{t('Are you sure you want to delete this warehouse? This action cannot be undone.')}</p>
    
    <svelte:fragment slot="footer" let:close>
      <Button variant="secondary" on:click={() => { close(); deleteWarehouseId = null; }}>{t('Cancel')}</Button>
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
