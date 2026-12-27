<script lang="ts">
  import { locale, t } from '$lib/i18n';
  import { warehouseOptions as loadWarehouses, type Option } from '$lib/shared/utils/options';
  import { getMovements, type StockMovement } from '$lib/shared/api/inventory';
  import { errorMessage } from '$lib/shared/api';
  import { onMount } from 'svelte';
  import Button from '$lib/shared/components/forms/Button.svelte';
  import Input from '$lib/shared/components/forms/Input.svelte';
  import Select from '$lib/shared/components/forms/Select.svelte';
  import Card from '$lib/shared/components/layout/Card.svelte';
  import Table from '$lib/shared/components/data/Table.svelte';
  import Badge from '$lib/shared/components/display/Badge.svelte';
  import Spinner from '$lib/shared/components/display/Spinner.svelte';
  import Alert from '$lib/shared/components/display/Alert.svelte';
  import Pagination from '$lib/shared/components/data/Pagination.svelte';
  import { latest } from '$lib/shared/utils/latest';

  const newest = latest();

  let transactions: StockMovement[] = [];
  let loading = true;
  let error: string | null = null;
  let searchQuery = '';
  let typeFilter = '';
  let warehouseFilter = '';
  let startDate = '';
  let endDate = '';
  let currentPage = 1;
  let totalPages = 1;
  let totalItems = 0;
  let pageSize = 10;

  const typeOptions = [
    { value: '', label: t('All Types') },
    { value: 'receipt', label: t('Receipt') },
    { value: 'shipment', label: t('Shipment') },
    { value: 'transfer_in', label: t('Transfer in') },
    { value: 'transfer_out', label: t('Transfer out') },
    { value: 'adjustment', label: t('Adjustment') },
    { value: 'cycle_count', label: t('Cycle count') },
    { value: 'return', label: t('Return') }
  ];

  let warehouseOptions: Option[] = [{ value: '', label: t('All Warehouses') }];

  const columns = [
    { key: 'date', label: t('Date'), sortable: true },
    { key: 'type', label: t('Type'), sortable: true },
    { key: 'reason', label: t('Reason'), sortable: true },
    { key: 'product', label: t('Product'), sortable: true },
    { key: 'warehouse', label: t('Warehouse'), sortable: true },
    { key: 'quantity', label: t('Qty'), sortable: true, align: 'right' as const },
    { key: 'user', label: t('User'), sortable: true }
  ];

  function getTypeVariant(type: string): 'green' | 'red' | 'blue' | 'yellow' | 'purple' | 'gray' {
    switch (type) {
      case 'receipt': return 'green';
      case 'shipment': return 'red';
      case 'transfer_in':
      case 'transfer_out': return 'blue';
      case 'cycle_count':
      case 'adjustment': return 'yellow';
      case 'return': return 'purple';
      default: return 'gray';
    }
  }

  async function loadTransactions() {
    loading = true;
    error = null;
    try {
      const response = await newest(getMovements({
        page: currentPage,
        pageSize,
        search: searchQuery,
        type: typeFilter,
        warehouseId: warehouseFilter,
        dateFrom: startDate,
        dateTo: endDate
      }));
      transactions = response.data;
      totalItems = response.total;
      totalPages = response.totalPages;
    } catch (err) {
      error = errorMessage(err, t('Failed to load transactions'));
    } finally {
      loading = false;
    }
  }

  function handleSearch() {
    currentPage = 1;
    loadTransactions();
  }


  function handlePageChange(newPage: number) {
    currentPage = newPage;
    loadTransactions();
  }

  function formatDate(dateStr: string): string {
    const date = new Date(dateStr);
    return date.toLocaleDateString(locale, {
      year: 'numeric',
      month: 'short',
      day: 'numeric',
      hour: '2-digit',
      minute: '2-digit'
    });
  }

  function clearFilters() {
    searchQuery = '';
    typeFilter = '';
    warehouseFilter = '';
    startDate = '';
    endDate = '';
    handleSearch();
  }

  onMount(async () => {
    loadTransactions();
    warehouseOptions = await loadWarehouses(t('All Warehouses'));
  });
</script>

<svelte:head>
  <title>{t('Inventory Transactions')} | ERP System</title>
</svelte:head>

<div class="page-container">
  <div class="page-header">
    <div class="header-content">
      <h1 class="page-title">{t('Inventory Transactions')}</h1>
      <p class="page-description">{t('View transaction history and stock movements')}</p>
    </div>
  </div>

  {#if error}
    <Alert variant="error" dismissible on:dismiss={() => error = null} class="mb-4">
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
            placeholder={t('Search by reference or product...')}
            bind:value={searchQuery}
            on:keydown={(e) => e.key === 'Enter' && handleSearch()}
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
          <Select
            id="warehouse"
            label={t('Warehouse')}
            options={warehouseOptions}
            bind:value={warehouseFilter}
            on:change={() => handleSearch()}
          />
        </div>
      </div>
      
      <div class="filter-row date-filters">
        <div class="filter-item">
          <Input
            id="startDate"
            label={t('Start Date')}
            type="date"
            bind:value={startDate}
          />
        </div>
        <div class="filter-item">
          <Input
            id="endDate"
            label={t('End Date')}
            type="date"
            bind:value={endDate}
          />
        </div>
        <div class="filter-item filter-actions">
          <Button variant="secondary" on:click={handleSearch}>
            {t('Search')}
          </Button>
          <Button variant="ghost" on:click={clearFilters}>
            {t('Clear')}
          </Button>
        </div>
      </div>
    </div>

    {#if loading}
      <div class="loading-container">
        <Spinner size="lg" />
        <p>{t('Loading transactions...')}</p>
      </div>
    {:else if transactions.length === 0}
      <div class="empty-container">
        <svg class="w-16 h-16 text-gray-300 mb-4" fill="none" stroke="currentColor" viewBox="0 0 24 24">
          <path stroke-linecap="round" stroke-linejoin="round" stroke-width="1.5" d="M9 5H7a2 2 0 00-2 2v12a2 2 0 002 2h10a2 2 0 002-2V7a2 2 0 00-2-2h-2M9 5a2 2 0 002 2h2a2 2 0 002-2M9 5a2 2 0 012-2h2a2 2 0 012 2m-3 7h3m-3 4h3m-6-4h.01M9 16h.01" />
        </svg>
        <p class="text-gray-500">{t('No transactions found')}</p>
      </div>
    {:else}
      <Table columns={columns} data={transactions}>
        <tbody>
          {#each transactions as transaction}
            <tr>
              <td>{formatDate(transaction.createdAt)}</td>
              <td>
                <Badge variant={getTypeVariant(transaction.movementType)}>
                  {transaction.movementType.replaceAll('_', ' ')}
                </Badge>
              </td>
              <td class="font-medium">{transaction.reason || transaction.referenceType || '—'}</td>
              <td>
                <div class="product-cell">
                  <span class="product-name">{transaction.productName}</span>
                  <span class="product-sku">{transaction.sku}</span>
                </div>
              </td>
              <td>{transaction.warehouseName}</td>
              <td class="text-right">
                <span class={transaction.quantity > 0 ? 'text-green-600' : 'text-red-600'}>
                  {transaction.quantity > 0 ? '+' : ''}{transaction.quantity}
                </span>
              </td>
              <td>{transaction.performedByName || '—'}</td>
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
    margin-bottom: 0.75rem;
  }

  .filter-row:last-child {
    margin-bottom: 0;
  }

  .filter-item {
    flex: 1;
    min-width: 200px;
  }

  .search-filter {
    flex: 2;
    min-width: 300px;
  }

  .date-filters .filter-item {
    min-width: 150px;
  }

  .filter-actions {
    display: flex;
    align-items: flex-end;
    gap: 0.5rem;
    padding-bottom: 0.25rem;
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

  .product-cell {
    display: flex;
    flex-direction: column;
  }

  .product-name {
    font-weight: 500;
  }

  .product-sku {
    font-size: 0.75rem;
    color: var(--color-gray-500);
  }

  @media (max-width: 768px) {
    .filter-row {
      flex-direction: column;
    }

    .filter-item,
    .search-filter {
      min-width: 100%;
    }

    .filter-actions {
      padding-bottom: 0;
    }
  }
</style>
