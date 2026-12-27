<script lang="ts">
  import { locale, t, value } from '$lib/i18n';
  import { closeReservation, getReservations, type StockReservation } from '$lib/shared/api/inventory';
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
  import { Package, Plus, Lock, Unlock, Calendar } from 'lucide-svelte';
  import { latest } from '$lib/shared/utils/latest';

  const newest = latest();

  let reservations: StockReservation[] = [];
  let loading = true;
  let error: string | null = null;
  let currentPage = 1;
  let totalPages = 1;
  let totalItems = 0;
  let pageSize = 25;
  let selectedReservation: StockReservation | null = null;
  let showReleaseModal = false;
  let releasing = false;

  const columns = [
    { key: 'productName', label: t('Product'), sortable: true },
    { key: 'sku', label: 'SKU', sortable: true },
    { key: 'quantity', label: t('Quantity'), sortable: true },
    { key: 'reservedFor', label: t('Reserved For'), sortable: true },
    { key: 'status', label: t('Status'), sortable: true },
    { key: 'expiresAt', label: t('Expires'), sortable: true },
    { key: 'actions', label: t('Actions'), sortable: false },
  ];

  async function loadReservations() {
    loading = true;
    error = null;
    try {
      const response = await newest(getReservations({ page: currentPage, pageSize }));
      reservations = response.data;
      totalItems = response.total;
      totalPages = response.totalPages;
    } catch (err) {
      error = errorMessage(err, t('Failed to load reservations'));
    } finally {
      loading = false;
    }
  }

  function getStatusVariant(status: string): 'green' | 'blue' | 'gray' | 'red' | 'yellow' {
    switch (status) {
      case 'active':
        return 'green';
      case 'fulfilled':
        return 'blue';
      case 'expired':
        return 'red';
      case 'released':
        return 'gray';
      default:
        return 'yellow';
    }
  }

  function formatDate(dateStr?: string | null): string {
    if (!dateStr) return '-';
    return new Date(dateStr).toLocaleDateString(locale, {
      month: 'short',
      day: 'numeric',
      year: 'numeric'
    });
  }

  function handleCreateReservation() {
    goto('/inventory/reservations/new');
  }

  function handleRelease(reservation: StockReservation) {
    selectedReservation = reservation;
    showReleaseModal = true;
  }

  async function confirmRelease() {
    if (!selectedReservation) return;
    releasing = true;
    try {
      await closeReservation(selectedReservation.id, 'release');
      toast.success(t('Reservation released'));
      showReleaseModal = false;
      selectedReservation = null;
      await loadReservations();
    } catch (err) {
      toast.error(errorMessage(err, t('Failed to release reservation')));
    } finally {
      releasing = false;
    }
  }

  onMount(() => {
    loadReservations();
  });
</script>

<svelte:head>
  <title>{t('Stock Reservations')} | ERP System</title>
</svelte:head>

<div class="page-container">
  <div class="page-header">
    <div class="header-content">
      <h1 class="page-title">{t('Stock Reservations')}</h1>
      <p class="page-description">{t('Manage reserved inventory for orders and transfers')}</p>
    </div>
    <div class="header-actions">
      <Button needs="inventory:write" variant="primary" on:click={handleCreateReservation}>
        <Plus class="w-4 h-4 mr-2" />
        {t('New Reservation')}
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
        <p>{t('Loading reservations...')}</p>
      </div>
    {:else}
      <Table {columns} data={reservations}>
        <svelte:fragment slot="cell" let:column let:row let:value={cell}>
          {#if column.key === 'productName'}
            <div class="flex items-center gap-2">
              <Package class="w-4 h-4 text-gray-500" />
              <span>{row.productName}</span>
            </div>
          {:else if column.key === 'status'}
            <Badge variant={getStatusVariant(row.status)} size="sm">
              {value(row.status, 'f')}
            </Badge>
          {:else if column.key === 'expiresAt'}
            <div class="flex items-center gap-1">
              <Calendar class="w-3 h-3 text-gray-400" />
              {formatDate(row.expiresAt)}
            </div>
          {:else if column.key === 'actions'}
            <div class="flex items-center gap-2">
              {#if row.status === 'active'}
                <Button needs="inventory:write"
                  variant="ghost"
                  size="sm"
                  on:click={() => handleRelease(row)}
                >
                  <Unlock class="w-4 h-4 mr-1" />
                  {t('Release')}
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
            loadReservations();
          }}
        />
      </div>
    {/if}
  </Card>
</div>

<Modal
  bind:open={showReleaseModal}
  title={t('Release Reservation')}
  size="sm"
>
  <p>
    {t('Are you sure you want to release the reservation for')}
    <strong>{selectedReservation?.productName}</strong>
    {t('({0} units)?', selectedReservation?.quantity)}
  </p>
  <p class="text-sm text-gray-500 mt-2">
    {t('This will make the reserved stock available for other orders.')}
  </p>

  <svelte:fragment slot="footer" let:close>
    <Button variant="secondary" on:click={() => { close(); showReleaseModal = false; }} disabled={releasing}>
      {t('Cancel')}
    </Button>
    <Button
      variant="primary"
      on:click={confirmRelease}
      loading={releasing}
    >
      {releasing ? t('Releasing...') : t('Release')}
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

