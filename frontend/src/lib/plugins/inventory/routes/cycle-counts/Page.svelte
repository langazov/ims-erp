<script lang="ts">
  import { locale, t, value } from '$lib/i18n';
  import { warehouseOptions as loadWarehouses, type Option } from '$lib/shared/utils/options';
  import { changeCycleCount, createCycleCount, getCycleCounts, recordCount, type CycleCount } from '$lib/shared/api/inventory';
  import { toast } from '$lib/shared/stores/toast';
  import { errorMessage } from '$lib/shared/api';
  import { onMount } from 'svelte';
  import Button from '$lib/shared/components/forms/Button.svelte';
  import Input from '$lib/shared/components/forms/Input.svelte';
  import Select from '$lib/shared/components/forms/Select.svelte';
  import Card from '$lib/shared/components/layout/Card.svelte';
  import Modal from '$lib/shared/components/layout/Modal.svelte';
  import Table from '$lib/shared/components/data/Table.svelte';
  import Badge from '$lib/shared/components/display/Badge.svelte';
  import Spinner from '$lib/shared/components/display/Spinner.svelte';
  import Alert from '$lib/shared/components/display/Alert.svelte';
  import Pagination from '$lib/shared/components/data/Pagination.svelte';
  import Progress from '$lib/shared/components/display/Progress.svelte';

  let cycleCounts: CycleCount[] = [];
  let loading = true;
  let error: string | null = null;
  let showCreateModal = false;
  let showDetailModal = false;
  let selectedCount: CycleCount | null = null;
  let searchQuery = '';
  let statusFilter = '';
  let currentPage = 1;
  let totalPages = 1;
  let totalItems = 0;
  let pageSize = 10;
  let saving = false;

  let newCount = {
    name: '',
    warehouseId: '',
    varianceThreshold: 5
  };

  const statusOptions = [
    { value: '', label: t('All Statuses') },
    { value: 'pending', label: t('Pending') },
    { value: 'in_progress', label: t('In Progress') },
    { value: 'completed', label: t('Completed') },
    { value: 'cancelled', label: t('Cancelled') }
  ];

  let warehouseOptions: Option[] = [{ value: '', label: t('Select Warehouse') }];

  const columns = [
    { key: 'name', label: t('Count Name'), sortable: true },
    { key: 'warehouse', label: t('Warehouse'), sortable: true },
    { key: 'status', label: t('Status'), sortable: true },
    { key: 'progress', label: t('Progress'), sortable: false },
    { key: 'created', label: t('Created'), sortable: true },
    { key: 'actions', label: t('Actions'), sortable: false }
  ];

  function getStatusVariant(status: string): 'gray' | 'blue' | 'green' | 'yellow' | 'red' {
    switch (status) {
      case 'pending': return 'gray';
      case 'in_progress': return 'blue';
      case 'completed': return 'green';
      case 'cancelled': return 'red';
      default: return 'gray';
    }
  }

  function getItemStatusVariant(status: string): 'gray' | 'green' | 'yellow' | 'red' {
    switch (status) {
      case 'pending': return 'gray';
      case 'counted': return 'green';
      case 'recount': return 'yellow';
      case 'resolved': return 'green';
      default: return 'gray';
    }
  }

  function getProgress(count: CycleCount): number {
    if (count.totalCounts === 0) return 0;
    return Math.round((count.completedCounts / count.totalCounts) * 100);
  }

  async function loadCycleCounts() {
    loading = true;
    error = null;
    try {
      const response = await getCycleCounts({ page: currentPage, pageSize, search: searchQuery, status: statusFilter });
      cycleCounts = response.data;
      totalItems = response.total;
      totalPages = response.totalPages;
    } catch (err) {
      error = errorMessage(err, t('Failed to load cycle counts'));
    } finally {
      loading = false;
    }
  }

  function handleSearch() {
    currentPage = 1;
    loadCycleCounts();
  }

  /** Shows a changed count in the list and in the open dialog. Returns null if the change failed. */
  async function change(action: () => Promise<CycleCount>, failed: string): Promise<CycleCount | null> {
    saving = true;
    try {
      const changed = await action();
      cycleCounts = cycleCounts.map((c) => (c.id === changed.id ? changed : c));
      if (selectedCount?.id === changed.id) selectedCount = changed;
      return changed;
    } catch (err) {
      toast.error(errorMessage(err, failed));
      return null;
    } finally {
      saving = false;
    }
  }

  async function handleCreateCount() {
    if (!newCount.name.trim() || !newCount.warehouseId) {
      toast.error(t('Enter a name and choose a warehouse'));
      return;
    }
    const create = () => createCycleCount({ ...newCount, varianceThreshold: Number(newCount.varianceThreshold) || 0 });
    if (!(await change(create, t('Failed to create cycle count')))) return;
    showCreateModal = false;
    newCount = { name: '', warehouseId: '', varianceThreshold: 5 };
    handleSearch();
  }

  function handleViewCount(count: CycleCount) {
    selectedCount = count;
    showDetailModal = true;
  }

  async function handleStartCount(count: CycleCount) {
    const started = await change(() => changeCycleCount(count.id, 'start'), t('Failed to start the count'));
    if (started) handleViewCount(started);
  }

  async function handleCompleteCount(count: CycleCount) {
    if (await change(() => changeCycleCount(count.id, 'complete'), t('Failed to complete the count'))) {
      toast.success(t('Count completed, the stock was corrected'));
      showDetailModal = false;
    }
  }

  async function handleCancelCount(count: CycleCount) {
    await change(() => changeCycleCount(count.id, 'cancel'), t('Failed to cancel the count'));
  }

  async function handleRecordCount(itemId: string, value: string) {
    const quantity = Number(value);
    if (value === '' || !Number.isInteger(quantity) || quantity < 0) {
      toast.error(t('Enter a whole number, 0 or more'));
      return;
    }
    const { id } = selectedCount!;
    await change(() => recordCount(id, itemId, quantity), t('Failed to record the count'));
  }

  function handlePageChange(newPage: number) {
    currentPage = newPage;
    loadCycleCounts();
  }

  function formatDate(dateString: string): string {
    return new Date(dateString).toLocaleDateString(locale, {
      year: 'numeric',
      month: 'short',
      day: 'numeric'
    });
  }

  onMount(async () => {
    loadCycleCounts();
    warehouseOptions = await loadWarehouses(t('Select Warehouse'));
  });
</script>

<svelte:head>
  <title>{t('Cycle Counts')} | ERP System</title>
</svelte:head>

<div class="page-container">
  <div class="page-header">
    <div class="header-content">
      <h1 class="page-title">{t('Cycle Counts')}</h1>
      <p class="page-description">{t('Manage inventory cycle counts and audits')}</p>
    </div>
    <div class="header-actions">
      <Button needs="inventory:write" variant="primary" on:click={() => showCreateModal = true}>
        {t('New Cycle Count')}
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
            placeholder={t('Search cycle counts...')}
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
          <Button variant="secondary" on:click={handleSearch}>
            {t('Search')}
          </Button>
        </div>
      </div>
    </div>

    {#if loading}
      <div class="loading-container">
        <Spinner size="lg" />
        <p>{t('Loading cycle counts...')}</p>
      </div>
    {:else if cycleCounts.length === 0}
      <div class="empty-container">
        <svg class="w-16 h-16 text-gray-300 mb-4" fill="none" stroke="currentColor" viewBox="0 0 24 24">
          <path stroke-linecap="round" stroke-linejoin="round" stroke-width="1.5" d="M9 5H7a2 2 0 00-2 2v12a2 2 0 002 2h10a2 2 0 002-2V7a2 2 0 00-2-2h-2M9 5a2 2 0 002 2h2a2 2 0 002-2M9 5a2 2 0 012-2h2a2 2 0 012 2m-6 9l2 2 4-4" />
        </svg>
        <p class="text-gray-500">{t('No cycle counts found')}</p>
        <Button needs="inventory:write" variant="primary" on:click={() => showCreateModal = true}>
          {t('Create First Count')}
        </Button>
      </div>
    {:else}
      <Table {columns}>
        <tbody>
          {#each cycleCounts as count}
            <tr>
              <td class="font-medium">{count.name}</td>
              <td>{count.warehouseName}</td>
              <td>
                <Badge variant={getStatusVariant(count.status)}>
                  {count.status.replace('_', ' ')}
                </Badge>
              </td>
              <td style="min-width: 150px;">
                <div class="progress-cell">
                  <Progress value={getProgress(count)} size="sm" />
                  <span class="progress-text">
                    {count.completedCounts}/{count.totalCounts}
                  </span>
                </div>
              </td>
              <td>{formatDate(count.createdAt)}</td>
              <td>
                <div class="actions-cell">
                  <Button variant="ghost" size="sm" on:click={() => handleViewCount(count)}>
                    {t('View')}
                  </Button>
                  {#if count.status === 'pending'}
                    <Button needs="inventory:write" variant="secondary" size="sm" on:click={() => handleStartCount(count)}>
                      {t('Start')}
                    </Button>
                  {/if}
                  {#if count.status === 'in_progress'}
                    <Button needs="inventory:approve" variant="primary" size="sm" on:click={() => handleCompleteCount(count)}>
                      {t('Complete')}
                    </Button>
                  {/if}
                  {#if count.status === 'pending' || count.status === 'in_progress'}
                    <Button needs="inventory:write" variant="ghost" size="sm" on:click={() => handleCancelCount(count)}>
                      {t('Cancel')}
                    </Button>
                  {/if}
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

{#if showCreateModal}
  <Modal open title={t('New Cycle Count')} size="md" on:close={() => showCreateModal = false}>
    <form on:submit|preventDefault={handleCreateCount}>
      <div class="form-group">
        <Input
          id="countName"
          label={t('Count Name')}
          placeholder={t('e.g., Q1 2024 Annual Count')}
          bind:value={newCount.name}
          required
        />
      </div>
      <div class="form-group">
        <Select
          id="warehouse"
          label={t('Warehouse')}
          options={warehouseOptions}
          bind:value={newCount.warehouseId}
          required
        />
      </div>
      <div class="form-group">
        <Input
          id="varianceThreshold"
          label={t('Variance Threshold (units)')}
          type="number"
          bind:value={newCount.varianceThreshold}
        />
        <p class="help-text">{t('Items with variance above this threshold will be flagged for recount')}</p>
      </div>
      <div class="form-actions">
        <Button variant="secondary" on:click={() => showCreateModal = false}>
          {t('Cancel')}
        </Button>
        <Button variant="primary" type="submit">
          {t('Create Count')}
        </Button>
      </div>
    </form>
  </Modal>
{/if}

{#if showDetailModal && selectedCount}
  <Modal open title={selectedCount.name} size="lg" on:close={() => showDetailModal = false}>
    <div class="detail-header">
      <div class="detail-info">
        <div class="info-item">
          <span class="info-label">{t('Warehouse:')}</span>
          <span class="info-value">{selectedCount.warehouseName}</span>
        </div>
        <div class="info-item">
          <span class="info-label">{t('Status:')}</span>
          <Badge variant={getStatusVariant(selectedCount.status)}>
            {selectedCount.status.replace('_', ' ')}
          </Badge>
        </div>
        <div class="info-item">
          <span class="info-label">{t('Created:')}</span>
          <span class="info-value">{formatDate(selectedCount.createdAt)}</span>
        </div>
        <div class="info-item">
          <span class="info-label">{t('Created By:')}</span>
          <span class="info-value">{selectedCount.createdBy}</span>
        </div>
      </div>
      <div class="progress-section">
        <span class="progress-label">{t('Progress')}</span>
        <Progress value={getProgress(selectedCount)} size="md" showLabel />
      </div>
    </div>

    {#if selectedCount.items.length > 0}
      <div class="items-section">
        <h3 class="section-title">{t('Items to Count')}</h3>
        <div class="items-table">
          <div class="items-header">
            <span>{t('SKU')}</span>
            <span>{t('Product')}</span>
            <span>{t('Location')}</span>
            <span>{t('System Qty')}</span>
            <span>{t('Counted Qty')}</span>
            <span>{t('Variance')}</span>
            <span>{t('Status')}</span>
          </div>
          {#each selectedCount.items as item}
            <div class="items-row">
              <span class="font-medium">{item.sku}</span>
              <span>{item.productName}</span>
              <span>{item.location}</span>
              <span>{item.systemQuantity}</span>
              {#if selectedCount.status === 'in_progress'}
                <span>
                  <input
                    type="number"
                    class="count-input"
                    placeholder={t('Enter count')}
                    min="0"
                    aria-label={t('Counted quantity of {0}', item.productName)}
                    value={item.countedQuantity}
                    disabled={saving}
                    on:change={(e) => handleRecordCount(item.id, (e.target as HTMLInputElement).value)}
                  />
                </span>
              {:else}
                <span>{item.countedQuantity ?? '-'}</span>
              {/if}
              <span class:variance-negative={item.variance !== null && item.variance < 0} class:variance-positive={item.variance !== null && item.variance > 0}>
                {item.variance !== null ? (item.variance > 0 ? '+' : '') + item.variance : '-'}
              </span>
              <span>
                <Badge variant={getItemStatusVariant(item.status)} size="sm">
                  {value(item.status, 'n')}
                </Badge>
              </span>
            </div>
          {/each}
        </div>
      </div>
    {:else}
      <div class="empty-items">
        <p>{selectedCount.status === 'pending' ? t('The items are listed when the count starts') : t('No items')}</p>
      </div>
    {/if}

    <div class="modal-actions">
      <Button variant="secondary" on:click={() => showDetailModal = false}>
        {t('Close')}
      </Button>
      {#if selectedCount.status === 'in_progress'}
        <Button needs="inventory:approve" variant="primary" on:click={() => { if (selectedCount) handleCompleteCount(selectedCount); }}>
          {t('Complete Count')}
        </Button>
      {/if}
    </div>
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

  .progress-cell {
    display: flex;
    align-items: center;
    gap: 0.75rem;
  }

  .progress-text {
    font-size: 0.875rem;
    color: var(--color-gray-600);
    white-space: nowrap;
  }

  .actions-cell {
    display: flex;
    gap: 0.5rem;
  }

  .form-group {
    margin-bottom: 1rem;
  }

  .help-text {
    font-size: 0.75rem;
    color: var(--color-gray-500);
    margin-top: 0.25rem;
  }

  .form-actions {
    display: flex;
    justify-content: flex-end;
    gap: 0.75rem;
    margin-top: 1.5rem;
    padding-top: 1rem;
    border-top: 1px solid var(--color-gray-200);
  }

  .detail-header {
    display: flex;
    justify-content: space-between;
    align-items: flex-start;
    margin-bottom: 1.5rem;
    padding-bottom: 1rem;
    border-bottom: 1px solid var(--color-gray-200);
  }

  .detail-info {
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
  }

  .info-item {
    display: flex;
    align-items: center;
    gap: 0.5rem;
  }

  .info-label {
    font-size: 0.875rem;
    color: var(--color-gray-500);
    min-width: 80px;
  }

  .info-value {
    font-weight: 500;
  }

  .progress-section {
    text-align: right;
  }

  .progress-label {
    display: block;
    font-size: 0.875rem;
    color: var(--color-gray-500);
    margin-bottom: 0.5rem;
  }

  .section-title {
    font-size: 1rem;
    font-weight: 600;
    margin-bottom: 0.75rem;
  }

  .items-table {
    border: 1px solid var(--color-gray-200);
    border-radius: 0.5rem;
    overflow: hidden;
  }

  .items-header {
    display: grid;
    grid-template-columns: 100px 1fr 80px 80px 100px 80px 80px;
    gap: 0.5rem;
    padding: 0.75rem;
    background-color: var(--color-gray-50);
    font-size: 0.75rem;
    font-weight: 600;
    color: var(--color-gray-600);
    text-transform: uppercase;
  }

  .items-row {
    display: grid;
    grid-template-columns: 100px 1fr 80px 80px 100px 80px 80px;
    gap: 0.5rem;
    padding: 0.75rem;
    border-top: 1px solid var(--color-gray-100);
    font-size: 0.875rem;
    align-items: center;
  }

  .count-input {
    width: 80px;
    padding: 0.25rem 0.5rem;
    border: 1px solid var(--color-gray-300);
    border-radius: 0.25rem;
    font-size: 0.875rem;
  }

  .count-input:focus {
    outline: none;
    border-color: var(--color-primary-500);
  }

  .variance-negative {
    color: var(--color-red-600);
  }

  .variance-positive {
    color: var(--color-green-600);
  }

  .empty-items {
    text-align: center;
    padding: 2rem;
    color: var(--color-gray-500);
  }

  .modal-actions {
    display: flex;
    justify-content: flex-end;
    gap: 0.75rem;
    margin-top: 1.5rem;
    padding-top: 1rem;
    border-top: 1px solid var(--color-gray-200);
  }
</style>
