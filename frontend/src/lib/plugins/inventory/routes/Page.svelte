<script lang="ts">
  import { t, value } from '$lib/i18n';
  import { warehouseOptions as loadWarehouses, type Option } from '$lib/shared/utils/options';
  import { getInventory, type InventoryItem } from '$lib/shared/api/inventory';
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

  let items: InventoryItem[] = [];
  let loading = true;
  let error: string | null = null;
  let searchQuery = '';
  let statusFilter: string = '';
  let warehouseFilter: string = '';
  let currentPage = 1;
  let totalPages = 1;
  let totalItems = 0;
  let pageSize = 10;

  const statusOptions = [
    { value: '', label: t('All Statuses') },
    { value: 'available', label: t('Available') },
    { value: 'low_stock', label: t('Low Stock') },
    { value: 'out_of_stock', label: t('Out of Stock') }
  ];

  let warehouseOptions: Option[] = [{ value: '', label: t('All Warehouses') }];

  const columns = [
    { key: 'sku', label: 'SKU', sortable: true },
    { key: 'product', label: t('Product'), sortable: true },
    { key: 'warehouse', label: t('Warehouse'), sortable: true },
    { key: 'quantity', label: t('Qty'), sortable: true },
    { key: 'reserved', label: t('Reserved'), sortable: true },
    { key: 'available', label: t('Available'), sortable: true },
    { key: 'status', label: t('Status'), sortable: true },
    { key: 'actions', label: t('Actions'), sortable: false }
  ];

  function getStatusVariant(status: string | undefined): 'green' | 'yellow' | 'red' {
    if (status === 'out_of_stock') return 'red';
    return status === 'low_stock' ? 'yellow' : 'green';
  }

  async function loadInventory() {
    loading = true;
    error = null;
    try {
      const response = await getInventory({ page: currentPage, pageSize, search: searchQuery, warehouseId: warehouseFilter, status: statusFilter });
      items = response.data;
      totalItems = response.total;
      totalPages = response.totalPages;
    } catch (err) {
      error = errorMessage(err, t('Failed to load inventory'));
    } finally {
      loading = false;
    }
  }

  function handleSearch() {
    currentPage = 1;
    loadInventory();
  }

  function handleRowClick(item: InventoryItem) {
    goto(`/inventory/items/${item.id}`);
  }

  function handlePageChange(newPage: number) {
    currentPage = newPage;
    loadInventory();
  }

  onMount(async () => {
    loadInventory();
    warehouseOptions = await loadWarehouses(t('All Warehouses'));
  });
</script>

<svelte:head>
  <title>{t('Inventory')} | ERP System</title>
</svelte:head>

<div class="page-container">
  <div class="page-header">
    <div class="header-content">
      <h1 class="page-title">{t('Inventory')}</h1>
      <p class="page-description">{t('Track stock levels and manage inventory across warehouses')}</p>
    </div>
    <div class="header-actions">
      <Button needs="inventory:write" variant="primary" on:click={() => goto('/inventory/adjustments/new')}>
        {t('New Adjustment')}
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
            placeholder={t('Search by SKU or product name...')}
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
            id="warehouse"
            label={t('Warehouse')}
            options={warehouseOptions}
            bind:value={warehouseFilter}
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
        <p>{t('Loading inventory...')}</p>
      </div>
    {:else if items.length === 0}
      <div class="empty-container">
        <svg class="w-16 h-16 text-gray-300 mb-4" fill="none" stroke="currentColor" viewBox="0 0 24 24">
          <path stroke-linecap="round" stroke-linejoin="round" stroke-width="1.5" d="M20 7l-8-4-8 4m16 0l-8 4m8-4v10l-8 4m0-10L4 7m8 4v10M4 7v10l8 4" />
        </svg>
        <p class="text-gray-500">{t('No inventory items found')}</p>
      </div>
    {:else}
      <Table {columns}>
        <tbody>
          {#each items as item}
            <tr on:click={() => handleRowClick(item)} class="clickable-row">
              <td class="font-medium">{item.sku}</td>
              <td>{item.productName}</td>
              <td>{item.warehouseName}</td>
              <td class="font-medium">{item.quantity}</td>
              <td>{item.reservedQuantity}</td>
              <td class={item.status !== 'available' ? 'text-red-600 font-medium' : ''}>
                {item.availableQuantity}
              </td>
              <td>
                <Badge variant={getStatusVariant(item.status)}>
                  {value(item.status)}
                </Badge>
              </td>
              <td>
                <div class="actions-cell">
                  <Button variant="ghost" size="sm">
                    {t('View')}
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
