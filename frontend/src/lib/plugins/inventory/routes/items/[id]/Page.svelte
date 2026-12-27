<script lang="ts">
  import { label, locale, t } from '$lib/i18n';
  import Input from '$lib/shared/components/forms/Input.svelte';
  import { createReservation, getInventoryById, getMovements, getReservations, type InventoryItem, type StockMovement, type StockReservation } from '$lib/shared/api/inventory';
  import { toast } from '$lib/shared/stores/toast';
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
  import Tabs from '$lib/shared/components/layout/Tabs.svelte';
  import Table from '$lib/shared/components/data/Table.svelte';
  import { ArrowLeft, Package, MapPin, History, TrendingUp, TrendingDown } from 'lucide-svelte';

  const itemId = $page.params.id;

  let item: InventoryItem | null = null;
  let transactions: StockMovement[] = [];
  let reservations: StockReservation[] = [];
  let loading = true;
  let error: string | null = null;
  let activeTab = 'overview';
  let showReserveModal = false;
  let reserveQuantity = 1;
  let reserveFor = '';
  let reserving = false;

  const reservationColumns = [
    { key: 'reservedFor', label: t('Reserved For'), sortable: true },
    { key: 'quantity', label: t('Quantity'), sortable: true },
    { key: 'status', label: t('Status'), sortable: true },
    { key: 'createdAt', label: t('Created'), sortable: true },
    { key: 'expiresAt', label: t('Expires'), sortable: true }
  ];

  const transactionColumns = [
    { key: 'movementType', label: t('Type'), sortable: true },
    { key: 'quantity', label: t('Quantity'), sortable: true },
    { key: 'reason', label: t('Reason'), sortable: true },
    { key: 'createdAt', label: t('Date'), sortable: true },
  ];

  async function loadItem() {
    error = null;
    try {
      item = await getInventoryById(itemId);
      const { productId, warehouseId } = item;
      const [movements, reserved] = await Promise.all([
        getMovements({ productId, warehouseId, pageSize: 50 }),
        getReservations({ itemId, pageSize: 50 })
      ]);
      transactions = movements.data;
      reservations = reserved.data;
    } catch (err) {
      error = errorMessage(err, t('Failed to load item'));
    } finally {
      loading = false;
    }
  }

  function getStatusVariant(status: string | undefined): 'green' | 'yellow' | 'red' {
    if (status === 'out_of_stock') return 'red';
    return status === 'low_stock' ? 'yellow' : 'green';
  }

  function getStatusLabel(status = ''): string {
    return label(status);
  }

  function getTransactionIcon(type: string) {
    switch (type) {
      case 'receipt':
        return TrendingUp;
      case 'shipment':
      case 'transfer_out':
        return TrendingDown;
      default:
        return History;
    }
  }

  function formatDate(dateStr?: string | null): string {
    if (!dateStr) return '-';
    return new Date(dateStr).toLocaleDateString(locale, {
      year: 'numeric',
      month: 'short',
      day: 'numeric',
      hour: '2-digit',
      minute: '2-digit'
    });
  }

  function formatCurrency(value: number): string {
    return new Intl.NumberFormat(locale, {
      style: 'currency',
      currency: 'USD'
    }).format(value);
  }

  const share = (part: number, whole: number) => (whole > 0 ? (part / whole) * 100 : 0);

  function handleBack() {
    goto('/inventory/items');
  }

  function handleReserve() {
    showReserveModal = true;
  }

  async function confirmReserve() {
    if (!item || reserveQuantity <= 0) return;
    reserving = true;
    try {
      await createReservation({ itemId, quantity: reserveQuantity, reservedFor: reserveFor.trim() });
      toast.success(t('Stock reserved'));
      showReserveModal = false;
      reserveQuantity = 1;
      reserveFor = '';
      await loadItem();
    } catch (err) {
      toast.error(errorMessage(err, t('Failed to reserve stock')));
    } finally {
      reserving = false;
    }
  }

  onMount(() => {
    loadItem();
  });
</script>

<svelte:head>
  <title>{t('Inventory Item')} | ERP System</title>
</svelte:head>

<div class="page-container">
  {#if loading}
    <div class="loading-container">
      <Spinner size="lg" />
      <p>{t('Loading item details...')}</p>
    </div>
  {:else if item}
    <div class="page-header">
      <div class="header-content">
        <Button variant="ghost" on:click={handleBack} class="back-button">
          <ArrowLeft class="w-4 h-4 mr-2" />
          {t('Back to Items')}
        </Button>
        <div class="header-title">
          <h1 class="page-title">{item.productName}</h1>
          <Badge variant={getStatusVariant(item.status)} size="md">
            {getStatusLabel(item.status)}
          </Badge>
        </div>
        <p class="page-description">
          {t('SKU: {0} • Location: {1}', item.sku, item.location || t('no location'))}
        </p>
      </div>
      <div class="header-actions">
        <Button needs="inventory:write" variant="secondary" on:click={handleReserve}>
          {t('Reserve Stock')}
        </Button>
      </div>
    </div>

    {#if error}
      <Alert variant="error" dismissible on:dismiss={() => error = null} class="mb-4">
        {error}
      </Alert>
    {/if}

    <Tabs bind:activeTab tabs={[
      { id: 'overview', label: t('Overview') },
      { id: 'transactions', label: t('Transactions') },
      { id: 'reservations', label: t('Reservations') }
    ]}>
      {#if activeTab === 'overview'}
        <div class="overview-grid">
          <Card class="stats-card">
            <div class="stat-item">
              <div class="stat-icon blue">
                <Package class="w-6 h-6" />
              </div>
              <div class="stat-content">
                <span class="stat-label">{t('Total Quantity')}</span>
                <span class="stat-value">{item.quantity}</span>
              </div>
            </div>
          </Card>

          <Card class="stats-card">
            <div class="stat-item">
              <div class="stat-icon green">
                <TrendingUp class="w-6 h-6" />
              </div>
              <div class="stat-content">
                <span class="stat-label">{t('Available')}</span>
                <span class="stat-value">{item.availableQuantity}</span>
              </div>
            </div>
          </Card>

          <Card class="stats-card">
            <div class="stat-item">
              <div class="stat-icon yellow">
                <TrendingDown class="w-6 h-6" />
              </div>
              <div class="stat-content">
                <span class="stat-label">{t('Reserved')}</span>
                <span class="stat-value">{item.reservedQuantity}</span>
              </div>
            </div>
          </Card>

          {#if item.unitCost !== undefined}<Card class="stats-card">
            <div class="stat-item">
              <div class="stat-icon purple">
                <MapPin class="w-6 h-6" />
              </div>
              <div class="stat-content">
                <span class="stat-label">{t('Unit Cost')}</span>
                <span class="stat-value">{formatCurrency(item.unitCost)}</span>
              </div>
            </div>
          </Card>{/if}
        </div>

        <div class="details-grid">
          <Card>
            <h2 class="section-title">{t('Stock Levels')}</h2>
            <div class="stock-levels">
              <div class="stock-bar-container">
                <div class="stock-bar-labels">
                  <span>{t('Available')}</span>
                  <span>{Math.round(share(item.availableQuantity, item.quantity))}%</span>
                </div>
                <div class="stock-bar">
                  <div 
                    class="stock-fill available"
                    style="width: {share(item.availableQuantity, item.quantity)}%"
                  ></div>
                  <div 
                    class="stock-fill reserved"
                    style="width: {share(item.reservedQuantity, item.quantity)}%"
                  ></div>
                </div>
                <div class="stock-legend">
                  <div class="legend-item">
                    <div class="legend-dot available"></div>
                    <span>{t('Available ({0})', item.availableQuantity)}</span>
                  </div>
                  <div class="legend-item">
                    <div class="legend-dot reserved"></div>
                    <span>{t('Reserved ({0})', item.reservedQuantity)}</span>
                  </div>
                </div>
              </div>

              <div class="reorder-info">
                <div class="reorder-item">
                  <span class="reorder-label">{t('Reorder Point')}</span>
                  <span class="reorder-value">{t('{0} units', item.lowStockThreshold)}</span>
                </div>
                {#if item.totalValue !== undefined}<div class="reorder-item">
                  <span class="reorder-label">{t('Stock Value')}</span>
                  <span class="reorder-value">{formatCurrency(item.totalValue)}</span>
                </div>{/if}
              </div>
            </div>
          </Card>

          <Card>
            <h2 class="section-title">{t('Location')}</h2>
            <div class="location-info">
              <div class="location-item">
                <span class="location-label">{t('Warehouse')}</span>
                <span class="location-value">{item.warehouseName}</span>
              </div>
              <div class="location-item">
                <span class="location-label">{t('Location Code')}</span>
                <span class="location-value">{(item.location || t('no location'))}</span>
              </div>
              <div class="location-item">
                <span class="location-label">{t('Last Movement')}</span>
                <span class="location-value">{formatDate(transactions[0]?.createdAt)}</span>
              </div>
            </div>
          </Card>
        </div>
      {:else if activeTab === 'transactions'}
        <Card>
          <Table columns={transactionColumns} data={transactions}>
            <svelte:fragment slot="cell" let:column let:row let:value>
              {#if column.key === 'movementType'}
                <div class="flex items-center gap-2">
                  <svelte:component this={getTransactionIcon(row.movementType)} class="w-4 h-4 text-gray-500" />
                  {label(row.movementType, 'n')}
                </div>
              {:else if column.key === 'quantity'}
                <span class={row.quantity > 0 ? 'text-green-600' : 'text-red-600'}>
                  {row.quantity > 0 ? '+' : ''}{row.quantity}
                </span>
              {:else if column.key === 'createdAt'}
                {formatDate(row.createdAt)}
              {:else}
                {value}
              {/if}
            </svelte:fragment>
          </Table>
        </Card>
      {:else if activeTab === 'reservations'}
        <Card>
          <Table columns={reservationColumns} data={reservations} emptyMessage={t('Nothing is reserved')}>
            <svelte:fragment slot="cell" let:column let:row let:value>
              {column.key === 'createdAt' || column.key === 'expiresAt' ? formatDate(value) : value}
            </svelte:fragment>
          </Table>
        </Card>
      {/if}
    </Tabs>
  {:else}
    <Alert variant="error">{error || t('Item not found')}</Alert>
  {/if}
</div>

<Modal
  bind:open={showReserveModal}
  title={t('Reserve Stock')}
  size="sm"
>
  <div class="reserve-form">
    <p class="mb-4">
      {t('Available to reserve:')} <strong>{t('{0} units', item?.availableQuantity)}</strong>
    </p>
    <label class="block text-sm font-medium text-gray-700 dark:text-gray-300 mb-2">
      {t('Quantity to Reserve')}
    </label>
    <input
      type="number"
      bind:value={reserveQuantity}
      min="1"
      max={item?.availableQuantity}
      class="w-full px-3 py-2 border border-gray-300 dark:border-gray-600 rounded-lg focus:ring-2 focus:ring-primary-500 dark:bg-gray-800"
    />
    <div class="mt-4">
      <Input id="reserveFor" label={t('Reserved for')} placeholder={t('e.g. a customer or a project')} required bind:value={reserveFor} />
    </div>
  </div>
  
  <svelte:fragment slot="footer" let:close>
    <Button variant="secondary" on:click={() => { close(); showReserveModal = false; }} disabled={reserving}>
      {t('Cancel')}
    </Button>
    <Button
      variant="primary"
      on:click={confirmReserve}
      loading={reserving}
      disabled={reserveQuantity <= 0 || reserveQuantity > (item?.availableQuantity || 0)}
    >
      {reserving ? t('Reserving...') : t('Reserve')}
    </Button>
  </svelte:fragment>
</Modal>

<style>
  .page-container {
    padding: 1.5rem;
    max-width: 1200px;
    margin: 0 auto;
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

  .header-title {
    display: flex;
    align-items: center;
    gap: 0.75rem;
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

  .overview-grid {
    display: grid;
    grid-template-columns: repeat(4, 1fr);
    gap: 1rem;
    margin-bottom: 1.5rem;
  }

  :global(.stats-card) {
    padding: 1.25rem;
  }

  .stat-item {
    display: flex;
    align-items: center;
    gap: 1rem;
  }

  .stat-icon {
    display: flex;
    align-items: center;
    justify-content: center;
    width: 3rem;
    height: 3rem;
    border-radius: 0.75rem;
  }

  .stat-icon.blue {
    background-color: var(--color-blue-100);
    color: var(--color-blue-600);
  }

  .stat-icon.green {
    background-color: var(--color-green-100);
    color: var(--color-green-600);
  }

  .stat-icon.yellow {
    background-color: var(--color-yellow-100);
    color: var(--color-yellow-600);
  }

  .stat-icon.purple {
    background-color: var(--color-purple-100);
    color: var(--color-purple-600);
  }

  .stat-content {
    display: flex;
    flex-direction: column;
  }

  .stat-label {
    font-size: 0.875rem;
    color: var(--color-gray-500);
  }

  .stat-value {
    font-size: 1.5rem;
    font-weight: 700;
    color: var(--color-gray-900);
  }

  .details-grid {
    display: grid;
    grid-template-columns: 2fr 1fr;
    gap: 1rem;
  }

  .section-title {
    font-size: 1.125rem;
    font-weight: 600;
    color: var(--color-gray-900);
    margin-bottom: 1rem;
  }

  .stock-levels {
    display: flex;
    flex-direction: column;
    gap: 1.5rem;
  }

  .stock-bar-container {
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
  }

  .stock-bar-labels {
    display: flex;
    justify-content: space-between;
    font-size: 0.875rem;
    color: var(--color-gray-600);
  }

  .stock-bar {
    height: 1.5rem;
    background-color: var(--color-gray-200);
    border-radius: 9999px;
    overflow: hidden;
    display: flex;
  }

  .stock-fill {
    height: 100%;
    transition: width 0.3s ease;
  }

  .stock-fill.available {
    background-color: var(--color-green-500);
  }

  .stock-fill.reserved {
    background-color: var(--color-yellow-500);
  }

  .stock-legend {
    display: flex;
    gap: 1rem;
    margin-top: 0.5rem;
  }

  .legend-item {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    font-size: 0.875rem;
    color: var(--color-gray-600);
  }

  .legend-dot {
    width: 0.75rem;
    height: 0.75rem;
    border-radius: 9999px;
  }

  .legend-dot.available {
    background-color: var(--color-green-500);
  }

  .legend-dot.reserved {
    background-color: var(--color-yellow-500);
  }

  .reorder-info {
    display: grid;
    grid-template-columns: repeat(2, 1fr);
    gap: 1rem;
    padding-top: 1rem;
    border-top: 1px solid var(--color-gray-200);
  }

  .reorder-item {
    display: flex;
    flex-direction: column;
    gap: 0.25rem;
  }

  .reorder-label {
    font-size: 0.875rem;
    color: var(--color-gray-500);
  }

  .reorder-value {
    font-size: 1.125rem;
    font-weight: 600;
    color: var(--color-gray-900);
  }

  .location-info {
    display: flex;
    flex-direction: column;
    gap: 1rem;
  }

  .location-item {
    display: flex;
    flex-direction: column;
    gap: 0.25rem;
  }

  .location-label {
    font-size: 0.875rem;
    color: var(--color-gray-500);
  }

  .location-value {
    font-size: 1rem;
    font-weight: 500;
    color: var(--color-gray-900);
  }

  .empty-state {
    text-align: center;
    padding: 3rem;
    color: var(--color-gray-500);
  }

  .reserve-form {
    padding: 1rem 0;
  }

  @media (max-width: 768px) {
    .page-header {
      flex-direction: column;
      gap: 1rem;
    }

    .overview-grid {
      grid-template-columns: repeat(2, 1fr);
    }

    .details-grid {
      grid-template-columns: 1fr;
    }

    .reorder-info {
      grid-template-columns: 1fr;
    }
  }
</style>

