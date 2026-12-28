<script lang="ts">
  import { fitTable } from '$lib/shared/actions/fitTable';
  import { label, locale, t } from '$lib/i18n';
  import { formatCurrency } from '$lib/shared/utils/helpers';
  import { errorMessage } from '$lib/shared/api';
  import { onMount } from 'svelte';
  import { goto } from '$lib/router';
  import { page } from '$lib/router';
  import ProjectLink from '$lib/plugins/time/components/ProjectLink.svelte';
  import { may } from '$lib/shared/stores/permissions';
  import Button from '$lib/shared/components/forms/Button.svelte';
  import Input from '$lib/shared/components/forms/Input.svelte';
  import Card from '$lib/shared/components/layout/Card.svelte';
  import Modal from '$lib/shared/components/layout/Modal.svelte';
  import ConfirmModal from '$lib/shared/components/layout/ConfirmModal.svelte';
  import Badge from '$lib/shared/components/display/Badge.svelte';
  import Spinner from '$lib/shared/components/display/Spinner.svelte';
  import Alert from '$lib/shared/components/display/Alert.svelte';
  import {
    getOrderById,
    invoiceOrder,
    setOrderProject,
    updateOrderStatus,
    type Order,
    type OrderStatus
  } from '$lib/shared/api/orders';
  import { toast } from '$lib/shared/stores/toast';

  const canEdit = may('order:write');
  const canManage = may('time:manage');
  let order: Order | null = null;
  let loading = true;
  let error: string | null = null;
  let actionLoading = false;

  let cancelModalOpen = false;
  let cancelling = false;

  let shipModalOpen = false;
  let trackingNumber = '';
  let shipping = false;

  $: orderId = $page.params.id;

  const statusSteps: OrderStatus[] = ['pending', 'confirmed', 'processing', 'shipped', 'delivered'];

  $: currentStepIndex = order ? statusSteps.indexOf(order.status) : -1;

  function getStepState(stepStatus: OrderStatus): 'complete' | 'current' | 'future' {
    if (!order) return 'future';
    const stepIndex = statusSteps.indexOf(stepStatus);
    if (stepIndex < currentStepIndex) return 'complete';
    if (stepIndex === currentStepIndex) return 'current';
    return 'future';
  }

  function formatDate(s: string): string {
    return new Date(s).toLocaleDateString(locale, {
      year: 'numeric',
      month: 'short',
      day: 'numeric',
      hour: '2-digit',
      minute: '2-digit'
    });
  }

  function getStatusVariant(status: OrderStatus): 'green' | 'yellow' | 'blue' | 'purple' | 'gray' {
    switch (status) {
      case 'pending': return 'yellow';
      case 'confirmed': return 'blue';
      case 'processing': return 'blue';
      case 'shipped': return 'purple';
      case 'delivered': return 'green';
      case 'cancelled': return 'gray';
      default: return 'gray';
    }
  }


  async function loadOrder() {
    loading = true;
    error = null;
    try {
      order = await getOrderById(orderId);
    } catch (e) {
      error = e instanceof Error ? e.message : t('Failed to load order');
    } finally {
      loading = false;
    }
  }

  async function performStatusUpdate(status: OrderStatus, successMsg: string) {
    if (!order) return;
    actionLoading = true;
    try {
      await updateOrderStatus(order.id, status);
      toast.success(successMsg);
      await loadOrder();
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('Failed to update order status'));
    } finally {
      actionLoading = false;
    }
  }

  async function handleConfirmOrder() {
    await performStatusUpdate('confirmed', t('Order confirmed'));
  }

  async function handleMarkProcessing() {
    await performStatusUpdate('processing', t('Order marked as processing'));
  }

  async function handleMarkDelivered() {
    await performStatusUpdate('delivered', t('Order marked as delivered'));
  }

  async function handleShipSubmit() {
    if (!order) return;
    shipping = true;
    try {
      await updateOrderStatus(order.id, 'shipped', trackingNumber.trim());
      toast.success(t('Order marked as shipped'));
      shipModalOpen = false;
      trackingNumber = '';
      await loadOrder();
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('Failed to mark order as shipped'));
    } finally {
      shipping = false;
    }
  }

  async function handleInvoice() {
    if (!order) return;
    actionLoading = true;
    try {
      const invoice = await invoiceOrder(order.id);
      toast.success(t('Draft invoice {0} created', invoice.invoiceNumber));
      goto(`/invoices/${invoice.id}`);
    } catch (e) {
      toast.error(errorMessage(e, t('Failed to create the invoice')));
    } finally {
      actionLoading = false;
    }
  }

  async function handleCancelConfirm() {
    if (!order) return;
    cancelling = true;
    try {
      await updateOrderStatus(order.id, 'cancelled');
      toast.success(t('Order cancelled'));
      cancelModalOpen = false;
      await loadOrder();
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('Failed to cancel order'));
    } finally {
      cancelling = false;
    }
  }

  onMount(loadOrder);
</script>

<div class="page-container">
  {#if loading}
    <div class="spinner-wrap">
      <Spinner size="lg" />
    </div>
  {:else if error}
    <div class="error-wrap">
      <Alert variant="error">{error}</Alert>
      <Button variant="secondary" on:click={() => goto('/orders')}>{t('← Back to Orders')}</Button>
    </div>
  {:else if order}
    <!-- Header -->
    <div class="page-header">
      <div class="header-left">
        <Button variant="ghost" size="sm" on:click={() => goto('/orders')}>{t('← Back to Orders')}</Button>
        <div class="header-info">
          <div class="header-top">
            <h1 class="order-number">{order.orderNumber}</h1>
            <Badge variant={getStatusVariant(order.status)} dot>
              {label(order.status, 'f')}
            </Badge>
          </div>
          <p class="order-meta">{order.clientName} · {formatDate(order.createdAt)}</p>
        </div>
      </div>
    </div>

    <!-- Status Timeline -->
    {#if order.status !== 'cancelled'}
      <Card>
        <div class="timeline">
          {#each statusSteps as step, i}
            {@const state = getStepState(step)}
            <div class="timeline-step">
              <div class="step-indicator-wrap">
                <div class="step-circle {state}">
                  {#if state === 'complete'}
                    <svg viewBox="0 0 16 16" fill="currentColor" width="12" height="12">
                      <path d="M13.854 3.646a.5.5 0 0 1 0 .708l-7 7a.5.5 0 0 1-.708 0l-3.5-3.5a.5.5 0 1 1 .708-.708L6.5 10.293l6.646-6.647a.5.5 0 0 1 .708 0z"/>
                    </svg>
                  {:else if state === 'current'}
                    <div class="step-dot"></div>
                  {/if}
                </div>
                {#if i < statusSteps.length - 1}
                  <div class="step-line {state === 'complete' ? 'active' : ''}"></div>
                {/if}
              </div>
              <span class="step-label {state}">{label(step, 'f')}</span>
            </div>
          {/each}
        </div>
      </Card>
    {:else}
      <Card>
        <div class="cancelled-indicator">
          <span class="cancelled-icon">✕</span>
          <span class="cancelled-text">{t('This order has been cancelled')}</span>
        </div>
      </Card>
    {/if}

    <div class="content-grid">
      <div class="main-col">
        <!-- Line Items -->
        <Card>
          <h2 class="section-title">{t('Order Items')}</h2>
          <table use:fitTable class="items-table">
            <thead>
              <tr>
                <th>{t('Product')}</th>
                <th class="text-right">{t('Qty')}</th>
                <th class="text-right">{t('Unit Price')}</th>
                <th class="text-right">{t('Total')}</th>
              </tr>
            </thead>
            <tbody>
              {#each order.items as item}
                <tr>
                  <td>{item.productName}</td>
                  <td class="text-right">{item.quantity}</td>
                  <td class="text-right">{formatCurrency(item.unitPrice, order.currency)}</td>
                  <td class="text-right font-medium">{formatCurrency(item.total, order.currency)}</td>
                </tr>
              {/each}
            </tbody>
            <tfoot>
              <tr class="subtotal-row">
                <td colspan="3" class="text-right label-cell">{t('Subtotal')}</td>
                <td class="text-right">{formatCurrency(order.subtotal, order.currency)}</td>
              </tr>
              <tr class="tax-row">
                <td colspan="3" class="text-right label-cell">{t('Tax')}</td>
                <td class="text-right">{formatCurrency(order.tax, order.currency)}</td>
              </tr>
              <tr class="total-row">
                <td colspan="3" class="text-right label-cell">{t('Total')}</td>
                <td class="text-right total-value">{formatCurrency(order.total, order.currency)}</td>
              </tr>
            </tfoot>
          </table>
        </Card>

        <!-- Shipping Address -->
        {#if order.shippingAddress}
          <Card>
            <h2 class="section-title">{t('Shipping Address')}</h2>
            <address class="address-block">
              {#if order.shippingAddress.street}<div>{order.shippingAddress.street}</div>{/if}
              {#if order.shippingAddress.city || order.shippingAddress.state}
                <div>
                  {[order.shippingAddress.city, order.shippingAddress.state].filter(Boolean).join(', ')}
                  {order.shippingAddress.postalCode || ''}
                </div>
              {/if}
              {#if order.shippingAddress.country}<div>{order.shippingAddress.country}</div>{/if}
            </address>
          </Card>
        {/if}

        <!-- Notes -->
        {#if order.notes}
          <Card>
            <h2 class="section-title">{t('Notes')}</h2>
            <p class="notes-text">{order.notes}</p>
          </Card>
        {/if}
      </div>

      <!-- Actions Panel -->
      <div class="actions-col">
        <Card>
          <h2 class="section-title">{t('Order Actions')}</h2>
          <div class="actions-list">
            {#if order.status === 'pending'}
              <Button needs="order:write"
                variant="primary"
                on:click={handleConfirmOrder}
                loading={actionLoading}
                disabled={actionLoading}
              >
                {t('Confirm Order')}
              </Button>
            {/if}
            {#if order.status === 'confirmed'}
              <Button needs="order:write"
                variant="primary"
                on:click={handleMarkProcessing}
                loading={actionLoading}
                disabled={actionLoading}
              >
                {t('Mark Processing')}
              </Button>
            {/if}
            {#if order.status === 'processing'}
              <Button needs="order:write"
                variant="primary"
                on:click={() => (shipModalOpen = true)}
                disabled={actionLoading}
              >
                {t('Mark Shipped')}
              </Button>
            {/if}
            {#if order.status === 'shipped'}
              <Button needs="order:write"
                variant="primary"
                on:click={handleMarkDelivered}
                loading={actionLoading}
                disabled={actionLoading}
              >
                {t('Mark Delivered')}
              </Button>
            {/if}
            {#if order.invoiceId}
              <Button needs="invoice:read" variant="secondary" on:click={() => goto(`/invoices/${order?.invoiceId}`)}>{t('View Invoice')}</Button>
            {:else if order.status !== 'pending' && order.status !== 'cancelled'}
              <Button needs="invoice:write" variant="secondary" on:click={handleInvoice} disabled={actionLoading}>{t('Create Invoice')}</Button>
            {/if}
            {#if !order.projectId && order.status !== 'cancelled' && $canEdit && $canManage}
              <Button needs={['time:read', 'time:manage', 'client:read']} variant="secondary" on:click={() => goto(`/time/projects/new?orderId=${order?.id}`)}>{t('Create Project')}</Button>
            {/if}
            {#if order.status !== 'shipped' && order.status !== 'delivered' && order.status !== 'cancelled'}
              <Button needs="order:write"
                variant="danger"
                on:click={() => (cancelModalOpen = true)}
                disabled={actionLoading}
              >
                {t('Cancel Order')}
              </Button>
            {/if}
          </div>
        </Card>

        <!-- Order Summary Card -->
        <Card>
          <h2 class="section-title">{t('Summary')}</h2>
          <div class="summary-rows">
            <div class="summary-row">
              <span class="summary-label">{t('Order #')}</span>
              <span class="summary-value mono">{order.orderNumber}</span>
            </div>
            <div class="summary-row">
              <span class="summary-label">{t('Client')}</span>
              <span class="summary-value">{order.clientName}</span>
            </div>
            <div class="summary-row">
              <span class="summary-label">{t('Project')}</span>
              <span class="summary-value"><ProjectLink projects={order.projectId ? [{ id: order.projectId, name: order.projectName }] : []} clientId={order.clientId} editable={$canEdit} save={async (projectId) => { if (order) order = await setOrderProject(order.id, projectId); }} /></span>
            </div>
            <div class="summary-row">
              <span class="summary-label">{t('Total')}</span>
              <span class="summary-value font-bold">{formatCurrency(order.total, order.currency)}</span>
            </div>
            {#if order.trackingNumber}
              <div class="summary-row">
                <span class="summary-label">{t('Tracking #')}</span>
                <span class="summary-value mono">{order.trackingNumber}</span>
              </div>
            {/if}
            <div class="summary-row">
              <span class="summary-label">{t('Created')}</span>
              <span class="summary-value">{formatDate(order.createdAt)}</span>
            </div>
          </div>
        </Card>
      </div>
    </div>
  {/if}
</div>

<!-- Ship Modal -->
<Modal bind:open={shipModalOpen} title={t('Mark as Shipped')} size="sm">
  <div class="modal-body">
    <p class="modal-text">{t('Enter a tracking number for this shipment (optional).')}</p>
    <Input
      id="tracking"
      label={t('Tracking Number')}
      type="text"
      placeholder={t('e.g. 1Z999AA1012345678')}
      bind:value={trackingNumber}
    />
  </div>
  <svelte:fragment slot="footer" let:close>
    <Button variant="secondary" on:click={close} disabled={shipping}>{t('Cancel')}</Button>
    <Button variant="primary" on:click={handleShipSubmit} loading={shipping}>
      {t('Mark Shipped')}
    </Button>
  </svelte:fragment>
</Modal>

<!-- Cancel Modal -->
<ConfirmModal
  bind:open={cancelModalOpen}
  title={t('Cancel Order')}
  message={t('Are you sure you want to cancel this order? This action cannot be undone.')}
  confirmLabel={t('Yes, Cancel Order')}
  cancelLabel={t('Keep Order')}
  variant="danger"
  loading={cancelling}
  on:confirm={handleCancelConfirm}
  on:cancel={() => (cancelModalOpen = false)}
/>

<style>
  .page-container {
    display: flex;
    flex-direction: column;
    gap: 1.5rem;
  }

  .spinner-wrap {
    display: flex;
    justify-content: center;
    padding: 4rem 0;
  }

  .error-wrap {
    display: flex;
    flex-direction: column;
    gap: 1rem;
    max-width: 500px;
  }

  .header-left {
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: 0.5rem;
  }

  .header-info {
    display: flex;
    flex-direction: column;
    gap: 0.25rem;
  }

  .header-top {
    display: flex;
    align-items: center;
    gap: 0.75rem;
  }

  .order-number {
    font-size: 1.5rem;
    font-weight: 700;
    color: var(--ink);
    margin: 0;
  }

  .order-meta {
    font-size: 0.9375rem;
    color: var(--muted);
    margin: 0;
  }

  /* Timeline */
  .timeline {
    display: flex;
    align-items: flex-start;
    gap: 0;
    padding: 0.5rem 0;
  }

  .timeline-step {
    display: flex;
    flex-direction: column;
    flex: 1;
    min-width: 0;
  }

  .step-indicator-wrap {
    display: flex;
    align-items: center;
    width: 100%;
    position: relative;
  }

  .step-circle {
    width: 28px;
    height: 28px;
    border-radius: 50%;
    display: flex;
    align-items: center;
    justify-content: center;
    flex-shrink: 0;
    border: 2px solid;
    transition: all 0.2s;
    z-index: 1;
  }

  .step-circle.complete {
    background: #059669;
    border-color: #059669;
    color: white;
  }

  .step-circle.current {
    background: var(--surface);
    border-color: var(--color-primary-600);
    color: var(--color-primary-600);
  }

  .step-circle.future {
    background: var(--surface);
    border-color: var(--line);
    color: var(--faint);
  }

  .step-dot {
    width: 8px;
    height: 8px;
    border-radius: 50%;
    background: var(--color-primary-600);
  }

  .step-line {
    flex: 1;
    height: 2px;
    background: var(--line);
  }

  .step-line.active {
    background: #059669;
  }

  .step-label {
    font-size: 0.8125rem;
    font-weight: 500;
    margin-top: 0.5rem;
  }

  .step-label.complete {
    color: #059669;
  }

  .step-label.current {
    color: var(--color-primary-600);
    font-weight: 700;
  }

  .step-label.future {
    color: var(--faint);
  }

  .cancelled-indicator {
    display: flex;
    align-items: center;
    justify-content: center;
    gap: 0.75rem;
    padding: 0.75rem;
  }

  .cancelled-icon {
    display: flex;
    align-items: center;
    justify-content: center;
    width: 28px;
    height: 28px;
    border-radius: 50%;
    background: #fee2e2;
    color: #dc2626;
    font-size: 0.9375rem;
    font-weight: 700;
  }

  .cancelled-text {
    font-size: 0.9375rem;
    font-weight: 500;
    color: #dc2626;
  }

  /* Content grid */
  .content-grid {
    display: grid;
    grid-template-columns: minmax(0, 1fr) 280px;
    gap: 1.5rem;
    align-items: start;
  }

  @media (max-width: 767px) {
    .content-grid {
      grid-template-columns: minmax(0, 1fr);
    }

  }

  .main-col {
    display: flex;
    flex-direction: column;
    gap: 1.5rem;
  }

  .actions-col {
    position: sticky;
    top: 1rem;
    display: flex;
    flex-direction: column;
    gap: 1rem;
  }

  /* Items table */
  .items-table {
    width: 100%;
    border-collapse: collapse;
    font-size: 0.9375rem;
  }

  .items-table thead tr th {
    padding: 0.5rem 0.75rem;
    font-size: 0.8125rem;
    font-weight: 600;
    color: var(--muted);
    border-bottom: 1px solid var(--line);
  }

  .items-table tbody tr td {
    padding: 0.75rem;
    color: var(--ink-soft);
    border-bottom: 1px solid var(--line);
    vertical-align: middle;
  }

  .items-table tfoot tr td {
    padding: 0.5rem 0.75rem;
    font-size: 0.9375rem;
    color: var(--ink-soft);
  }

  .subtotal-row td {
    padding-top: 0.75rem;
    border-top: 1px solid var(--line);
  }

  .tax-row td {
    color: var(--muted);
  }

  .total-row td {
    padding-top: 0.5rem;
    border-top: 2px solid var(--line);
    font-weight: 700;
  }

  .total-value {
    font-size: 1rem;
    color: var(--ink);
  }

  .text-right {
    text-align: right;
  }

  .label-cell {
    color: var(--muted);
  }

  .font-medium {
    font-weight: 600;
  }

  .address-block {
    font-style: normal;
    font-size: 0.9375rem;
    color: var(--ink-soft);
    line-height: 1.75;
  }

  .notes-text {
    font-size: 0.9375rem;
    color: var(--ink-soft);
    white-space: pre-wrap;
    margin: 0;
  }

  /* Actions */
  .actions-list {
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
  }

  /* Summary */
  .summary-rows {
    display: flex;
    flex-direction: column;
    gap: 0.625rem;
  }

  .summary-row {
    display: flex;
    justify-content: space-between;
    align-items: baseline;
    gap: 0.5rem;
  }

  .summary-label {
    font-size: 0.8125rem;
    font-weight: 500;
    color: var(--muted);
  }

  .summary-value {
    font-size: 0.9375rem;
    color: var(--ink);
    text-align: right;
  }

  .summary-value.mono {
    font-size: 0.875rem;
  }

  .summary-value.font-bold {
    font-weight: 700;
  }

  /* Modal */
  .modal-body {
    display: flex;
    flex-direction: column;
    gap: 1rem;
  }

  .modal-text {
    font-size: 0.9375rem;
    color: var(--ink-soft);
    margin: 0;
  }

  .items-table th {
    text-align: left;
  }

  .items-table th.text-right {
    text-align: right;
  }
</style>
