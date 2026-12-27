<script lang="ts">
  import { t, value } from '$lib/i18n';
  import { decideAdjustment, getAdjustments, type StockAdjustment } from '$lib/shared/api/inventory';
  import { toast } from '$lib/shared/stores/toast';
  import { errorMessage } from '$lib/shared/api';
  import { onMount } from 'svelte';
  import { goto } from '$lib/router';
  import Button from '$lib/shared/components/forms/Button.svelte';
  import Card from '$lib/shared/components/layout/Card.svelte';
  import Badge from '$lib/shared/components/display/Badge.svelte';
  import Spinner from '$lib/shared/components/display/Spinner.svelte';
  import Alert from '$lib/shared/components/display/Alert.svelte';
  import Modal from '$lib/shared/components/layout/Modal.svelte';
  import Table from '$lib/shared/components/data/Table.svelte';
  import Pagination from '$lib/shared/components/data/Pagination.svelte';
  import { Plus, CheckCircle, XCircle, AlertTriangle } from 'lucide-svelte';
  import { latest } from '$lib/shared/utils/latest';

  const newest = latest();

  let adjustments: StockAdjustment[] = [];
  let loading = true;
  let error: string | null = null;
  let currentPage = 1;
  let totalPages = 1;
  let totalItems = 0;
  let pageSize = 25;
  let selectedAdjustment: StockAdjustment | null = null;
  let showApproveModal = false;
  let showRejectModal = false;
  let processing = false;

  const columns = [
    { key: 'productName', label: t('Product'), sortable: true },
    { key: 'sku', label: 'SKU', sortable: true },
    { key: 'currentQuantity', label: t('Current'), sortable: true },
    { key: 'adjustedQuantity', label: t('Adjusted'), sortable: true },
    { key: 'difference', label: t('Difference'), sortable: true },
    { key: 'status', label: t('Status'), sortable: true },
    { key: 'actions', label: t('Actions'), sortable: false },
  ];

  async function loadAdjustments() {
    loading = true;
    error = null;
    try {
      const response = await newest(getAdjustments({ page: currentPage, pageSize }));
      adjustments = response.data;
      totalItems = response.total;
      totalPages = response.totalPages;
    } catch (err) {
      error = errorMessage(err, t('Failed to load adjustments'));
    } finally {
      loading = false;
    }
  }

  function getStatusVariant(status: string): 'green' | 'yellow' | 'red' {
    switch (status) {
      case 'approved':
        return 'green';
      case 'pending':
        return 'yellow';
      case 'rejected':
        return 'red';
      default:
        return 'yellow';
    }
  }

  function handleCreateAdjustment() {
    goto('/inventory/adjustments/new');
  }

  function handleApprove(adjustment: StockAdjustment) {
    selectedAdjustment = adjustment;
    showApproveModal = true;
  }

  function handleReject(adjustment: StockAdjustment) {
    selectedAdjustment = adjustment;
    showRejectModal = true;
  }

  async function decide(decision: 'approve' | 'reject') {
    if (!selectedAdjustment) return;
    processing = true;
    try {
      await decideAdjustment(selectedAdjustment.id, decision);
      toast.success(decision === 'approve' ? t('Adjustment approved, the stock was changed') : t('Adjustment rejected'));
      await loadAdjustments();
      showApproveModal = false;
      showRejectModal = false;
      selectedAdjustment = null;
    } catch (err) {
      toast.error(errorMessage(err, t('The adjustment could not be changed')));
    } finally {
      processing = false;
    }
  }


  onMount(() => {
    loadAdjustments();
  });
</script>

<svelte:head>
  <title>{t('Inventory Adjustments')} | ERP System</title>
</svelte:head>

<div class="page-container">
  <div class="page-header">
    <div class="header-content">
      <h1 class="page-title">{t('Inventory Adjustments')}</h1>
      <p class="page-description">{t('Request and approve inventory quantity adjustments')}</p>
    </div>
    <div class="header-actions">
      <Button needs="inventory:write" variant="primary" on:click={handleCreateAdjustment}>
        <Plus class="w-4 h-4 mr-2" />
        {t('New Adjustment')}
      </Button>
    </div>
  </div>

  {#if error}
    <Alert variant="error" dismissible on:dismiss={() => error = null} class="mb-4">
      {error}
    </Alert>
  {/if}

  <Card>
    {#if loading}
      <div class="loading-container">
        <Spinner size="lg" />
        <p>{t('Loading adjustments...')}</p>
      </div>
    {:else}
      <Table {columns} data={adjustments}>
        <svelte:fragment slot="cell" let:column let:row let:value={cell}>
          {#if column.key === 'productName'}
            <div class="flex flex-col">
              <span class="font-medium">{row.productName}</span>
              <span class="text-sm text-gray-500">{row.warehouseName}</span>
            </div>
          {:else if column.key === 'difference'}
            <span class={row.difference > 0 ? 'text-green-600' : 'text-red-600'}>
              {row.difference > 0 ? '+' : ''}{row.difference}
            </span>
          {:else if column.key === 'status'}
            <Badge variant={getStatusVariant(row.status)} size="sm">
              {value(row.status, 'f')}
            </Badge>
          {:else if column.key === 'actions'}
            <div class="flex items-center gap-2">
              {#if row.status === 'pending'}
                <Button needs="inventory:approve"
                  variant="ghost"
                  size="sm"
                  on:click={() => handleApprove(row)}
                >
                  <CheckCircle class="w-4 h-4 mr-1 text-green-600" />
                  {t('Approve')}
                </Button>
                <Button needs="inventory:approve"
                  variant="ghost"
                  size="sm"
                  on:click={() => handleReject(row)}
                >
                  <XCircle class="w-4 h-4 mr-1 text-red-600" />
                  {t('Reject')}
                </Button>
              {:else}
                <span class="text-gray-400 text-sm">-</span>
              {/if}
            </div>
          {:else}
            {cell}
          {/if}
        </svelte:fragment>
      </Table>

      <div class="pagination-container">
        <Pagination
          {currentPage}
          {totalPages}
          {totalItems}
          bind:pageSize
          on:pageChange={(e) => {
            currentPage = e.detail;
            loadAdjustments();
          }}
        />
      </div>
    {/if}
  </Card>
</div>

<Modal
  bind:open={showApproveModal}
  title={t('Approve Adjustment')}
  size="sm"
>
  <div class="modal-content">
    <AlertTriangle class="w-12 h-12 text-yellow-500 mx-auto mb-4" />
    <p class="text-center">
      {t('Are you sure you want to approve this adjustment?')}
    </p>
    {#if selectedAdjustment}
      <div class="adjustment-details mt-4">
        <p><strong>{t('Product:')}</strong> {selectedAdjustment.productName}</p>
        <p><strong>{t('Current:')}</strong> {selectedAdjustment.currentQuantity}</p>
        <p><strong>{t('Adjusted:')}</strong> {selectedAdjustment.adjustedQuantity}</p>
        <p><strong>{t('Reason:')}</strong> {selectedAdjustment.reason}</p>
      </div>
    {/if}
  </div>
  
  <svelte:fragment slot="footer" let:close>
    <Button variant="secondary" on:click={() => { close(); showApproveModal = false; }} disabled={processing}>
      {t('Cancel')}
    </Button>
    <Button
      variant="primary"
      on:click={() => decide('approve')}
      loading={processing}
    >
      {processing ? t('Approving...') : t('Approve')}
    </Button>
  </svelte:fragment>
</Modal>

<Modal
  bind:open={showRejectModal}
  title={t('Reject Adjustment')}
  size="sm"
>
  <div class="modal-content">
    <AlertTriangle class="w-12 h-12 text-red-500 mx-auto mb-4" />
    <p class="text-center">
      {t('Are you sure you want to reject this adjustment?')}
    </p>
    {#if selectedAdjustment}
      <div class="adjustment-details mt-4">
        <p><strong>{t('Product:')}</strong> {selectedAdjustment.productName}</p>
        <p><strong>{t('Current:')}</strong> {selectedAdjustment.currentQuantity}</p>
        <p><strong>{t('Adjusted:')}</strong> {selectedAdjustment.adjustedQuantity}</p>
        <p><strong>{t('Reason:')}</strong> {selectedAdjustment.reason}</p>
      </div>
    {/if}
  </div>
  
  <svelte:fragment slot="footer" let:close>
    <Button variant="secondary" on:click={() => { close(); showRejectModal = false; }} disabled={processing}>
      {t('Cancel')}
    </Button>
    <Button
      variant="danger"
      on:click={() => decide('reject')}
      loading={processing}
    >
      {processing ? t('Rejecting...') : t('Reject')}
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

  .pagination-container {
    display: flex;
    justify-content: center;
    padding: 1rem;
    border-top: 1px solid var(--color-gray-200);
  }

  .modal-content {
    padding: 1rem 0;
  }

  .adjustment-details {
    background-color: var(--color-gray-50);
    padding: 1rem;
    border-radius: 0.5rem;
  }

  .adjustment-details p {
    margin: 0.25rem 0;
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

