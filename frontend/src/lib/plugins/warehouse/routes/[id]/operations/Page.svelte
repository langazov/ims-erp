<script lang="ts">
  import { locale, t } from '$lib/i18n';
  import { statusOptions, statusVariant, typeLabels } from '$lib/plugins/warehouse/operations';
  import { cancelOperation, completeOperation, getOperations, startOperation, type OperationType, type WarehouseOperation } from '$lib/shared/api/warehouse';
  import { errorMessage } from '$lib/shared/api';
  import { onMount } from 'svelte';
  import { page } from '$lib/router';
  import { goto } from '$lib/router';
  import Button from '$lib/shared/components/forms/Button.svelte';
  import Card from '$lib/shared/components/layout/Card.svelte';
  import Badge from '$lib/shared/components/display/Badge.svelte';
  import Spinner from '$lib/shared/components/display/Spinner.svelte';
  import Alert from '$lib/shared/components/display/Alert.svelte';
  import Modal from '$lib/shared/components/layout/Modal.svelte';
  import Table from '$lib/shared/components/data/Table.svelte';
  import Select from '$lib/shared/components/forms/Select.svelte';
  import { Plus, ArrowLeft, Package, ArrowRightLeft, ArrowUpRight } from 'lucide-svelte';

  const warehouseId = $page.params.id;

  let operations: WarehouseOperation[] = [];
  let loading = true;
  let error: string | null = null;
  let statusFilter = '';
  const statusFilters = [{ value: '', label: t('All Statuses') }, ...statusOptions];
  $: rows = operations.filter((o) => !statusFilter || o.status === statusFilter).map((o) => ({ ...o, itemCount: o.items.length }));
  let selectedOperation: WarehouseOperation | null = null;
  let showActionModal = false;
  let actionType: 'start' | 'complete' | 'cancel' | null = null;
  let processing = false;

  const actions = {
    start: { title: t('Start Operation'), message: t('Start this operation?') },
    complete: {
      title: t('Complete Operation'),
      message: t('All planned quantities count as done and the stock changes. To enter other quantities, open the operation instead.')
    },
    cancel: { title: t('Cancel Operation'), message: t('Cancel this operation? It cannot be started again.') }
  };

  const columns = [
    { key: 'type', label: t('Type'), sortable: true },
    { key: 'reference', label: t('Reference'), sortable: true },
    { key: 'status', label: t('Status'), sortable: true },
    { key: 'itemCount', label: t('Items'), sortable: true },
    { key: 'createdAt', label: t('Created'), sortable: true },
    { key: 'actions', label: t('Actions'), sortable: false },
  ];

  async function loadOperations() {
    loading = true;
    error = null;
    try {
      operations = await getOperations(warehouseId);
    } catch (err) {
      error = errorMessage(err, t('Failed to load operations'));
    } finally {
      loading = false;
    }
  }

  function getTypeIcon(type: string) {
    switch (type) {
      case 'receipt':
        return Package;
      case 'issue':
        return ArrowUpRight;
      case 'transfer':
        return ArrowRightLeft;
      default:
        return Package;
    }
  }


  function formatDate(dateStr?: string): string {
    if (!dateStr) return '-';
    return new Date(dateStr).toLocaleDateString(locale, {
      month: 'short',
      day: 'numeric',
      hour: '2-digit',
      minute: '2-digit'
    });
  }

  function handleCreateOperation() {
    goto(`/warehouse/${warehouseId}/operations/new`);
  }

  function handleBack() {
    goto(`/warehouse/${warehouseId}`);
  }

  function handleViewOperation(operation: { id: string }) {
    goto(`/warehouse/${warehouseId}/operations/${operation.id}`);
  }

  function handleAction(operation: WarehouseOperation, action: 'start' | 'complete' | 'cancel') {
    selectedOperation = operation;
    actionType = action;
    showActionModal = true;
  }

  async function confirmAction() {
    if (!selectedOperation || !actionType) return;
    processing = true;
    error = null;
    const change = { start: startOperation, complete: completeOperation, cancel: cancelOperation }[actionType];
    try {
      const changed = await change(warehouseId, selectedOperation.id);
      operations = operations.map((o) => (o.id === changed.id ? changed : o));
    } catch (err) {
      error = errorMessage(err, t('The operation could not be changed'));
    } finally {
      showActionModal = false;
      processing = false;
    }
  }


  onMount(() => {
    loadOperations();
  });
</script>

<svelte:head>
  <title>{t('Warehouse Operations')} | ERP System</title>
</svelte:head>

<div class="page-container">
  <div class="page-header">
    <div class="header-content">
      <Button variant="ghost" on:click={handleBack} class="back-button">
        <ArrowLeft class="w-4 h-4 mr-2" />
        {t('Back to Warehouse')}
      </Button>
      <h1 class="page-title">{t('Warehouse Operations')}</h1>
      <p class="page-description">{t('Manage inventory operations for this warehouse')}</p>
    </div>
    <div class="header-actions">
      <Button needs={['warehouse:write', 'product:read']} variant="primary" on:click={handleCreateOperation}>
        <Plus class="w-4 h-4 mr-2" />
        {t('New Operation')}
      </Button>
    </div>
  </div>

  {#if error}
    <Alert variant="error" dismissible on:dismiss={() => error = null} class="mb-4">
      {error}
    </Alert>
  {/if}

  <Card>
    <div class="mb-4 max-w-xs">
      <Select id="status" label={t('Status')} options={statusFilters} bind:value={statusFilter} />
    </div>
    {#if loading}
      <div class="loading-container">
        <Spinner size="lg" />
        <p>{t('Loading operations...')}</p>
      </div>
    {:else}
      <Table {columns} data={rows}>
        <svelte:fragment slot="cell" let:column let:row let:value>
          {#if column.key === 'type'}
            <div class="flex items-center gap-2">
              <svelte:component this={getTypeIcon(row.type)} class="w-4 h-4 text-gray-500" />
              <span>{typeLabels[row.type as OperationType]}</span>
            </div>
          {:else if column.key === 'status'}
            <Badge variant={statusVariant(row.status)} size="sm">
              {row.status.replace('_', ' ')}
            </Badge>
          {:else if column.key === 'createdAt'}
            {formatDate(row.createdAt)}
          {:else if column.key === 'actions'}
            <div class="flex items-center gap-2">
              <Button
                variant="ghost"
                size="sm"
                on:click={() => handleViewOperation(row)}
              >
                {t('View')}
              </Button>
              {#if row.status === 'pending'}
                <Button needs="warehouse:write"
                  variant="ghost"
                  size="sm"
                  on:click={() => handleAction(row, 'start')}
                >
                  {t('Start')}
                </Button>
                <Button needs="warehouse:write"
                  variant="ghost"
                  size="sm"
                  class="text-red-600 hover:text-red-700"
                  on:click={() => handleAction(row, 'cancel')}
                >
                  {t('Cancel')}
                </Button>
              {:else if row.status === 'in_progress'}
                <Button needs="warehouse:write"
                  variant="ghost"
                  size="sm"
                  on:click={() => handleAction(row, 'complete')}
                >
                  {t('Complete')}
                </Button>
                <Button needs="warehouse:write"
                  variant="ghost"
                  size="sm"
                  class="text-red-600 hover:text-red-700"
                  on:click={() => handleAction(row, 'cancel')}
                >
                  {t('Cancel')}
                </Button>
              {/if}
            </div>
          {:else}
            {value}
          {/if}
        </svelte:fragment>
      </Table>
    {/if}
  </Card>
</div>

<Modal
  bind:open={showActionModal}
  title={actionType ? actions[actionType].title : ''}
  size="sm"
>
  <p>{selectedOperation?.reference}: {actionType ? actions[actionType].message : ''}</p>
  
  <svelte:fragment slot="footer" let:close>
    <Button variant="secondary" on:click={() => { close(); showActionModal = false; }} disabled={processing}>
      {t('Cancel')}
    </Button>
    <Button
      variant={actionType === 'cancel' ? 'danger' : 'primary'}
      on:click={confirmAction}
      loading={processing}
    >
      {processing ? t('Processing...') : t('Confirm')}
    </Button>
  </svelte:fragment>
</Modal>

<style>
  .page-container {
    padding: 1.5rem;
    max-width: 1200px;
    margin: 0 auto;
  }

  .page-header {
    display: flex;
    justify-content: space-between;
    align-items: flex-start;
    margin-bottom: 1.5rem;
  }

  .header-content {
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
  }

  .back-button {
    align-self: flex-start;
  }

  .page-title {
    font-size: 1.875rem;
    font-weight: 700;
    color: var(--color-gray-900);
    margin: 0;
  }

  .page-description {
    color: var(--color-gray-500);
    margin: 0;
  }

  .header-actions {
    display: flex;
    gap: 0.5rem;
  }

  .loading-container {
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    padding: 3rem;
    gap: 1rem;
    color: var(--color-gray-500);
  }

  @media (max-width: 768px) {
    .page-header {
      flex-direction: column;
      gap: 1rem;
    }

    .header-actions {
      width: 100%;
    }
  }
</style>

