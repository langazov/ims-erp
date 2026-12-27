<script lang="ts">
  import { mayOpen } from '$lib/router/permissions';
  import { label, locale, t } from '$lib/i18n';
  import { methodLabels, methodOptions } from '$lib/plugins/payments/methods';
  import { onMount } from 'svelte';
  import { goto } from '$lib/router';
  import Button from '$lib/shared/components/forms/Button.svelte';
  import Input from '$lib/shared/components/forms/Input.svelte';
  import Select from '$lib/shared/components/forms/Select.svelte';
  import Card from '$lib/shared/components/layout/Card.svelte';
  import Table from '$lib/shared/components/data/Table.svelte';
  import Badge from '$lib/shared/components/display/Badge.svelte';
  import Spinner from '$lib/shared/components/display/Spinner.svelte';
  import Alert from '$lib/shared/components/display/Alert.svelte';
  import Pagination from '$lib/shared/components/data/Pagination.svelte';
  import ConfirmModal from '$lib/shared/components/layout/ConfirmModal.svelte';
  import EmptyState from '$lib/shared/components/display/EmptyState.svelte';
  import {
    getPayments,
    getPaymentStats,
    cancelPayment,
    type Payment,
    type PaymentStatus,
    type PaymentMethod,
    type PaymentStats
  } from '$lib/shared/api/payments';
  import { toast } from '$lib/shared/stores/toast';
  import { latest } from '$lib/shared/utils/latest';

  const newest = latest();

  let payments: Payment[] = [];
  let loading = true;
  let error: string | null = null;
  let searchQuery = '';
  let statusFilter: PaymentStatus | '' = '';
  let methodFilter: PaymentMethod | '' = '';
  let currentPage = 1;
  let totalPages = 1;
  let totalItems = 0;
  let pageSize = 10;

  let stats: PaymentStats | null = null;

  let cancelTarget: Payment | null = null;
  let cancelModalOpen = false;
  let cancelling = false;

  const statusOptions = [
    { value: '', label: t('All Statuses') },
    { value: 'pending', label: t('Pending') },
    { value: 'processing', label: t('Processing') },
    { value: 'completed', label: t('Completed') },
    { value: 'failed', label: t('Failed') },
    { value: 'refunded', label: t('Refunded') },
    { value: 'cancelled', label: t('Cancelled') }
  ];

  const methodFilters = [{ value: '', label: t('All Methods') }, ...methodOptions];

  const columns = [
    { key: 'paymentNumber', label: t('Payment #'), sortable: true },
    { key: 'clientName', label: t('Client'), sortable: true },
    { key: 'invoiceNumber', label: t('Invoice #'), sortable: false },
    { key: 'amount', label: t('Amount'), sortable: true },
    { key: 'method', label: t('Method'), sortable: true },
    { key: 'status', label: t('Status'), sortable: true },
    { key: 'paidAt', label: t('Date'), sortable: true },
    { key: 'actions', label: t('Actions'), sortable: false }
  ];

  function formatCurrency(amount: number, currency = 'USD'): string {
    return new Intl.NumberFormat(locale, { style: 'currency', currency }).format(amount);
  }

  function formatDate(dateStr: string | null): string {
    if (!dateStr) return '—';
    return new Date(dateStr).toLocaleDateString(locale, {
      year: 'numeric',
      month: 'short',
      day: 'numeric'
    });
  }

  function getStatusVariant(status: PaymentStatus): 'green' | 'yellow' | 'red' | 'gray' | 'blue' {
    switch (status) {
      case 'completed': return 'green';
      case 'pending': return 'yellow';
      case 'processing': return 'blue';
      case 'failed': return 'red';
      case 'refunded': return 'gray';
      case 'cancelled': return 'gray';
      default: return 'gray';
    }
  }


  async function loadStats() {
    try {
      stats = await getPaymentStats();
    } catch {
      stats = null;
    }
  }

  async function loadPayments() {
    loading = true;
    error = null;
    try {
      const filter: Record<string, unknown> = {
        page: currentPage,
        pageSize
      };
      if (statusFilter) filter.status = statusFilter;
      if (methodFilter) filter.method = methodFilter;
      if (searchQuery.trim()) filter.search = searchQuery.trim();

      const response = await newest(getPayments(filter as any));
      payments = response.data;
      totalPages = response.totalPages;
      totalItems = response.total;
    } catch (e) {
      error = e instanceof Error ? e.message : t('Failed to load payments');
    } finally {
      loading = false;
    }
  }

  function handleFilterChange() {
    currentPage = 1;
    loadPayments();
  }

  function openCancelModal(payment: Payment) {
    cancelTarget = payment;
    cancelModalOpen = true;
  }

  async function handleCancelConfirm() {
    if (!cancelTarget) return;
    cancelling = true;
    try {
      await cancelPayment(cancelTarget.id);
      toast.success(t('Payment {0} cancelled', cancelTarget.paymentNumber));
      cancelModalOpen = false;
      cancelTarget = null;
      await loadPayments();
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('Failed to cancel payment'));
    } finally {
      cancelling = false;
    }
  }

  onMount(() => {
    loadStats();
    loadPayments();
  });
</script>

<div class="page-container">
  <div class="page-header">
    <div>
      <h1 class="page-title">{t('Payments')}</h1>
      <p class="page-subtitle">{t('Track and manage all payment transactions')}</p>
    </div>
    <nav class="flex flex-wrap gap-2">
      <Button variant="secondary" size="sm" on:click={() => goto('/payments/reconcile')}>{t('Reconcile')}</Button>
      <Button variant="secondary" size="sm" on:click={() => goto('/payments/payouts')}>{t('Payouts')}</Button>
      <Button variant="secondary" size="sm" on:click={() => goto('/payments/disputes')}>{t('Disputes')}</Button>
    </nav>
  </div>

  <!-- Stats Bar -->
  {#if stats}
    <div class="stats-bar">
      <div class="stat-item">
        <span class="stat-label">{t('Today')}</span>
        <span class="stat-value">{formatCurrency(stats.totalAmountToday)}</span>
      </div>
      <div class="stat-divider"></div>
      <div class="stat-item">
        <span class="stat-label">{t('This Month')}</span>
        <span class="stat-value">{formatCurrency(stats.totalAmountThisMonth)}</span>
      </div>
      <div class="stat-divider"></div>
      <div class="stat-item">
        <span class="stat-label">{t('Total Collected')}</span>
        <span class="stat-value">{formatCurrency(stats.totalAmountCollected)}</span>
      </div>
      <div class="stat-divider"></div>
      <div class="stat-item">
        <span class="stat-label">{t('Pending')}</span>
        <span class="stat-value stat-pending">{stats.pending}</span>
      </div>
      <div class="stat-item">
        <span class="stat-label">{t('Completed')}</span>
        <span class="stat-value stat-completed">{stats.completed}</span>
      </div>
      <div class="stat-item">
        <span class="stat-label">{t('Failed')}</span>
        <span class="stat-value stat-failed">{stats.failed}</span>
      </div>
    </div>
  {/if}

  <Card>
    <!-- Filters -->
    <div class="filters-row">
      <div class="search-wrap">
        <Input
          id="search"
          label=""
          type="text"
          placeholder={t('Search payments...')}
          bind:value={searchQuery}
        />
      </div>
      <div class="filter-wrap">
        <Select
          id="status-filter"
          label=""
          options={statusOptions}
          bind:value={statusFilter}
          on:change={handleFilterChange}
        />
      </div>
      <div class="filter-wrap">
        <Select
          id="method-filter"
          label=""
          options={methodFilters}
          bind:value={methodFilter}
          on:change={handleFilterChange}
        />
      </div>
      <Button variant="secondary" on:click={handleFilterChange}>{t('Search')}</Button>
    </div>

    {#if error}
      <Alert variant="error" dismissible on:dismiss={() => (error = null)}>{error}</Alert>
    {/if}

    {#if loading}
      <div class="spinner-wrap">
        <Spinner size="lg" />
      </div>
    {:else if payments.length === 0}
      <EmptyState
        title={t('No payments found')}
        description={t('No payments match your current filters.')}
        icon="💳"
      />
    {:else}
      <Table {columns}>
        <tbody>
          {#each payments as payment (payment.id)}
            <tr
              class="table-row"
              on:click={() => goto(`/payments/${payment.id}`)}
              role="button"
              tabindex="0"
              on:keydown={(e) => e.key === 'Enter' && goto(`/payments/${payment.id}`)}
            >
              <td class="td">{payment.paymentNumber}</td>
              <td class="td">{payment.clientName}</td>
              <td class="td">
                {#if $mayOpen('/invoices/1')}
                  <a href="/invoices/{payment.invoiceId}" class="link" on:click|stopPropagation>{payment.invoiceNumber}</a>
                {:else}
                  {payment.invoiceNumber}
                {/if}
              </td>
              <td class="td font-medium">{formatCurrency(payment.amount, payment.currency)}</td>
              <td class="td">{methodLabels[payment.method] ?? payment.method}</td>
              <td class="td">
                <Badge variant={getStatusVariant(payment.status)} dot>
                  {label(payment.status, 'n')}
                </Badge>
              </td>
              <td class="td">{formatDate(payment.paidAt ?? payment.createdAt)}</td>
              <td class="td actions-cell" on:click|stopPropagation>
                {#if payment.status === 'pending' || payment.status === 'processing'}
                  <Button
                    variant="ghost"
                    size="sm"
                    on:click={() => openCancelModal(payment)}
                  >
                    {t('Cancel')}
                  </Button>
                {/if}
                <Button
                  variant="ghost"
                  size="sm"
                  on:click={() => goto(`/payments/${payment.id}`)}
                >
                  {t('View')}
                </Button>
              </td>
            </tr>
          {/each}
        </tbody>
      </Table>

      {#if totalPages > 1}
        <div class="pagination-wrap">
          <Pagination
            currentPage={currentPage}
            totalPages={totalPages}
            totalItems={totalItems}
            bind:pageSize
            on:pageChange={(e) => {
              currentPage = e.detail;
              loadPayments();
            }}
          />
        </div>
      {/if}
    {/if}
  </Card>
</div>

<ConfirmModal
  bind:open={cancelModalOpen}
  title={t('Cancel Payment')}
  message={t('Are you sure you want to cancel payment {0}? This action cannot be undone.', cancelTarget?.paymentNumber)}
  confirmLabel={t('Cancel Payment')}
  cancelLabel={t('Keep Payment')}
  variant="danger"
  loading={cancelling}
  on:confirm={handleCancelConfirm}
  on:cancel={() => (cancelModalOpen = false)}
/>

<style>
  .page-container {
    padding: 1.5rem;
    max-width: 1400px;
    margin: 0 auto;
    display: flex;
    flex-direction: column;
    gap: 1.5rem;
  }

  .page-header {
    display: flex;
    align-items: center;
    justify-content: space-between;
  }

  .page-title {
    font-size: 1.5rem;
    font-weight: 700;
    color: var(--color-gray-900, #111827);
    margin: 0;
  }

  .page-subtitle {
    font-size: 0.875rem;
    color: var(--color-gray-500, #6b7280);
    margin: 0.25rem 0 0;
  }

  .stats-bar {
    display: flex;
    align-items: center;
    gap: 1.5rem;
    padding: 1rem 1.25rem;
    background: var(--color-white, #ffffff);
    border: 1px solid var(--color-gray-200, #e5e7eb);
    border-radius: 0.75rem;
    flex-wrap: wrap;
  }

  .stat-item {
    display: flex;
    flex-direction: column;
    gap: 0.125rem;
  }

  .stat-label {
    font-size: 0.75rem;
    color: var(--color-gray-500, #6b7280);
    font-weight: 500;
  }

  .stat-value {
    font-size: 1rem;
    font-weight: 700;
    color: var(--color-gray-900, #111827);
  }

  .stat-pending { color: #d97706; }
  .stat-completed { color: #059669; }
  .stat-failed { color: #dc2626; }

  .stat-divider {
    width: 1px;
    height: 2rem;
    background: var(--color-gray-200, #e5e7eb);
  }

  .filters-row {
    display: flex;
    gap: 0.75rem;
    align-items: flex-end;
    margin-bottom: 1rem;
    flex-wrap: wrap;
  }

  .search-wrap {
    flex: 1;
    min-width: 200px;
  }

  .filter-wrap {
    width: 160px;
  }

  .spinner-wrap {
    display: flex;
    justify-content: center;
    padding: 3rem 0;
  }

  .table-row {
    cursor: pointer;
    transition: background-color 0.15s;
  }

  .table-row:hover {
    background-color: var(--color-gray-50, #f9fafb);
  }

  .td {
    padding: 0.75rem 1rem;
    font-size: 0.875rem;
    color: var(--color-gray-700, #374151);
    border-bottom: 1px solid var(--color-gray-100, #f3f4f6);
    vertical-align: middle;
  }

  .font-medium {
    font-weight: 600;
  }

  .link {
    color: var(--color-primary-600, #2563eb);
    text-decoration: none;
    font-weight: 500;
  }

  .link:hover {
    text-decoration: underline;
  }

  .actions-cell {
    display: flex;
    gap: 0.25rem;
    align-items: center;
  }

  .pagination-wrap {
    margin-top: 1rem;
    display: flex;
    justify-content: center;
  }
</style>
