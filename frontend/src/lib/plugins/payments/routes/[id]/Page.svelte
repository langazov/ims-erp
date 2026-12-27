<script lang="ts">
  import Link from '$lib/shared/components/display/Link.svelte';
  import { label, server, t, value } from '$lib/i18n';
  import { methodLabels } from '$lib/plugins/payments/methods';
  import { onMount } from 'svelte';
  import { goto } from '$lib/router';
  import { page } from '$lib/router';
  import Button from '$lib/shared/components/forms/Button.svelte';
  import Input from '$lib/shared/components/forms/Input.svelte';
  import Textarea from '$lib/shared/components/forms/Textarea.svelte';
  import Card from '$lib/shared/components/layout/Card.svelte';
  import Modal from '$lib/shared/components/layout/Modal.svelte';
  import ConfirmModal from '$lib/shared/components/layout/ConfirmModal.svelte';
  import Badge from '$lib/shared/components/display/Badge.svelte';
  import Spinner from '$lib/shared/components/display/Spinner.svelte';
  import Alert from '$lib/shared/components/display/Alert.svelte';
  import {
    getPaymentById,
    refundPayment,
    cancelPayment,
    type Payment,
    type PaymentMethod
  } from '$lib/shared/api/payments';
  import { day, disputeOver, kept, moment, money, statusVariant, stripeVariant } from '$lib/plugins/payments/display';
  import { may } from '$lib/shared/stores/permissions';
  import { toast } from '$lib/shared/stores/toast';

  const canRefund = may('payment:refund');
  let payment: Payment | null = null;
  let loading = true;
  let error: string | null = null;

  let refundModalOpen = false;
  let refundAmount = '';
  let refundReason = '';
  let refundLoading = false;
  let refundError: string | null = null;

  let cancelModalOpen = false;
  let cancelling = false;

  $: paymentId = $page.params.id;
  $: refundable = payment ? kept(payment) : 0;

  const formatMethodLabel = (method: PaymentMethod) => methodLabels[method] ?? method;

  async function loadPayment() {
    loading = true;
    error = null;
    try {
      payment = await getPaymentById(paymentId);
    } catch (e) {
      error = e instanceof Error ? e.message : t('Failed to load payment');
    } finally {
      loading = false;
    }
  }

  function openRefundModal() {
    if (payment) refundAmount = String(refundable);
    refundReason = '';
    refundError = null;
    refundModalOpen = true;
  }

  async function handleRefund() {
    if (!payment) return;
    const amt = parseFloat(refundAmount);
    if (isNaN(amt) || amt <= 0) {
      refundError = t('Please enter a valid refund amount');
      return;
    }
    if (amt > refundable) {
      refundError = t('At most {0} can be refunded', refundable);
      return;
    }
    if (!refundReason.trim()) {
      refundError = t('Please provide a reason for the refund');
      return;
    }
    refundLoading = true;
    refundError = null;
    try {
      const refunds = (await refundPayment(payment.id, { amount: amt, reason: refundReason.trim() })).refunds ?? [];
      if (refunds.at(-1)?.status === 'pending') toast.info(t('The refund was requested. Stripe has not confirmed it yet.'));
      else toast.success(t('Payment refunded successfully'));
      refundModalOpen = false;
      await loadPayment();
    } catch (e) {
      refundError = e instanceof Error ? e.message : t('Failed to process refund');
    } finally {
      refundLoading = false;
    }
  }

  async function handleCancel() {
    if (!payment) return;
    cancelling = true;
    try {
      await cancelPayment(payment.id);
      toast.success(t('Payment cancelled successfully'));
      cancelModalOpen = false;
      await loadPayment();
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('Failed to cancel payment'));
    } finally {
      cancelling = false;
    }
  }

  onMount(loadPayment);
</script>

<div class="page-container">
  {#if loading}
    <div class="spinner-wrap">
      <Spinner size="lg" />
    </div>
  {:else if error}
    <div class="error-wrap">
      <Alert variant="error">{error}</Alert>
      <Button variant="secondary" on:click={() => goto('/payments')}>{t('← Back to Payments')}</Button>
    </div>
  {:else if payment}
    <!-- Header -->
    <div class="page-header">
      <div class="header-left">
        <Button variant="ghost" size="sm" on:click={() => goto('/payments')}>{t('← Back')}</Button>
        <div class="header-info">
          <div class="header-top">
            <h1 class="payment-number">{payment.paymentNumber}</h1>
            <Badge variant={statusVariant(payment.status)} dot>
              {label(payment.status, 'n')}
            </Badge>
          </div>
          <p class="client-name">{payment.clientName}</p>
        </div>
      </div>
      <div class="amount-display">{money(payment.amount, payment.currency)}</div>
    </div>

    {#if payment.disputeStatus}
      <Alert variant={payment.disputeStatus === 'lost' ? 'error' : disputeOver(payment.disputeStatus) ? 'info' : 'warning'} title={t('The client disputed this payment: {0}', value(payment.disputeStatus))}>
        {#if payment.lostAmount > 0}{t('{0} was taken back, so the invoice is due again.', money(payment.lostAmount, payment.currency))}{/if}
        <Link class="font-medium underline" href="/payments/disputes">{t('Disputes')}</Link>
      </Alert>
    {/if}

    <div class="content-grid">
      <div class="main-col">
        <!-- Payment Details -->
        <Card>
          <h2 class="section-title">{t('Payment Details')}</h2>
          <div class="details-grid">
            <div class="detail-item">
              <span class="detail-label">{t('Payment Method')}</span>
              <span class="detail-value">{formatMethodLabel(payment.method)}</span>
            </div>
            <div class="detail-item">
              <span class="detail-label">{t('Currency')}</span>
              <span class="detail-value">{payment.currency}</span>
            </div>
            <div class="detail-item">
              <span class="detail-label">{t('Gateway Reference')}</span>
              <span class="detail-value">{payment.gatewayReference ?? 'N/A'}</span>
            </div>
            <div class="detail-item">
              <span class="detail-label">{t('Paid At')}</span>
              <span class="detail-value">{moment(payment.paidAt)}</span>
            </div>
            {#if payment.refundedAmount > 0}
              <div class="detail-item">
                <span class="detail-label">{label('refunded', 'n')}</span>
                <span class="detail-value">{money(payment.refundedAmount, payment.currency)}</span>
              </div>
            {/if}
            {#if payment.settlementCurrency}
              <div class="detail-item">
                <span class="detail-label">{t('Stripe fee')}</span>
                <span class="detail-value">{money(payment.fee, payment.settlementCurrency)}</span>
              </div>
              <div class="detail-item">
                <span class="detail-label">{t('After the fee')}</span>
                <span class="detail-value">{money(payment.netAmount, payment.settlementCurrency)}</span>
              </div>
            {/if}
            {#if payment.payoutId}
              <div class="detail-item">
                <span class="detail-label">{t('Payout')}</span>
                <Link class="invoice-link" href="/payments/payouts/{payment.payoutId}">{t('View')}</Link>
              </div>
            {/if}
            {#if payment.processorResponse}
              <div class="detail-item full-width">
                <span class="detail-label">{t('Processor message')}</span>
                <span class="detail-value">{server(payment.processorResponse)}</span>
              </div>
            {/if}
            {#if payment.notes}
              <div class="detail-item full-width">
                <span class="detail-label">{t('Notes')}</span>
                <span class="detail-value">{payment.notes}</span>
              </div>
            {/if}
          </div>
        </Card>

        {#if payment.refunds?.length}
          <Card>
            <h2 class="section-title">{t('Refunds')}</h2>
            <ul class="space-y-3 text-sm text-gray-700 dark:text-gray-300">
              {#each payment.refunds as refund (refund.id)}
                <li>
                  <span class="font-medium">{money(refund.amount, payment.currency)}</span>
                  <Badge variant={stripeVariant(refund.status)}>{label(refund.status, 'n')}</Badge>
                  {day(refund.createdAt)} · {server(refund.reason)}
                  {#if refund.status === 'failed'}<p class="text-red-600 dark:text-red-400">{t('The money did not reach the client: {0}', server(refund.problem))}</p>{/if}
                </li>
              {/each}
            </ul>
            {#if payment.refundedAmount > 0}
              <p class="mt-3 text-sm text-gray-500 dark:text-gray-400">{t('A refund does not change the invoice. Create a credit note for it as well, otherwise the refunded amount is due again.')}</p>
            {/if}
          </Card>
        {/if}

        <!-- Invoice -->
        <Card>
          <h2 class="section-title">{t('Related Invoice')}</h2>
          <div class="invoice-link-row">
            <span class="detail-label">{t('Invoice')}</span>
            <Link href="/invoices/{payment.invoiceId}" class="invoice-link">
              {payment.invoiceNumber} →
            </Link>
          </div>
        </Card>

        <!-- Timestamps -->
        <Card>
          <h2 class="section-title">{t('Timestamps')}</h2>
          <div class="details-grid">
            <div class="detail-item">
              <span class="detail-label">{t('Created')}</span>
              <span class="detail-value">{moment(payment.createdAt)}</span>
            </div>
            <div class="detail-item">
              <span class="detail-label">{t('Last Updated')}</span>
              <span class="detail-value">{moment(payment.updatedAt)}</span>
            </div>
          </div>
        </Card>
      </div>

      <!-- Actions Panel -->
      <div class="actions-col">
        <Card>
          <h2 class="section-title">{t('Actions')}</h2>
          <div class="actions-list">
            {#if payment.checkoutUrl}
              <a class="invoice-link" href={payment.checkoutUrl} target="_blank" rel="noopener noreferrer">{t('Open payment page')}</a>
              <p class="text-sm text-gray-500">{t('Send this page\'s address to the client. The invoice is paid once Stripe confirms it.')}</p>
            {/if}
            {#if payment.stripeUrl}
              <a class="invoice-link" href={payment.stripeUrl} target="_blank" rel="noopener noreferrer">{t('Open in Stripe')}</a>
            {/if}
            {#if payment.submitted}
              <p class="text-sm text-gray-500">{t('The client has paid. Stripe is waiting for the money, which can take a few days.')}</p>
            {/if}
            {#if payment.status === 'completed' && refundable > 0 && $canRefund}
              <Button needs="payment:refund" variant="secondary" on:click={openRefundModal}>
                {t('Refund Payment')}
              </Button>
            {/if}
            {#if payment.status === 'pending' || (payment.status === 'processing' && !payment.submitted)}
              <Button needs="payment:write" variant="danger" on:click={() => (cancelModalOpen = true)}>
                {t('Cancel Payment')}
              </Button>
            {/if}
            <Button variant="ghost" on:click={() => goto('/payments')}>
              {t('Back to Payments')}
            </Button>
          </div>
        </Card>
      </div>
    </div>
  {/if}
</div>

<!-- Refund Modal -->
<Modal bind:open={refundModalOpen} title={t('Refund Payment')} size="md">
  <div class="modal-body">
    {#if refundError}
      <Alert variant="error" dismissible on:dismiss={() => (refundError = null)}>{refundError}</Alert>
    {/if}
    <Input
      id="refund-amount"
      label={t('Refund Amount')}
      type="number"
      placeholder="0.00"
      bind:value={refundAmount}
    />
    <Textarea
      id="refund-reason"
      label={t('Reason for Refund')}
      placeholder={t('Enter reason for refund...')}
      bind:value={refundReason}
      rows={3}
    />
  </div>
  <svelte:fragment slot="footer" let:close>
    <Button variant="secondary" on:click={close} disabled={refundLoading}>{t('Cancel')}</Button>
    <Button variant="primary" on:click={handleRefund} loading={refundLoading}>
      {t('Process Refund')}
    </Button>
  </svelte:fragment>
</Modal>

<!-- Cancel Modal -->
<ConfirmModal
  bind:open={cancelModalOpen}
  title={t('Cancel Payment')}
  message={t('Are you sure you want to cancel this payment? This action cannot be undone.')}
  confirmLabel={t('Yes, Cancel Payment')}
  cancelLabel={t('Keep Payment')}
  variant="danger"
  loading={cancelling}
  on:confirm={handleCancel}
  on:cancel={() => (cancelModalOpen = false)}
/>

<style>
  .page-container {
    padding: 1.5rem;
    max-width: 1100px;
    margin: 0 auto;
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

  .page-header {
    display: flex;
    align-items: center;
    justify-content: space-between;
    flex-wrap: wrap;
    gap: 1rem;
  }

  .header-left {
    display: flex;
    align-items: flex-start;
    gap: 1rem;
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

  .payment-number {
    font-size: 1.5rem;
    font-weight: 700;
    color: var(--color-gray-900, #111827);
    margin: 0;
  }

  .client-name {
    font-size: 0.875rem;
    color: var(--color-gray-500, #6b7280);
    margin: 0;
  }

  .amount-display {
    font-size: 2rem;
    font-weight: 800;
    color: var(--color-gray-900, #111827);
  }

  .content-grid {
    display: grid;
    grid-template-columns: 1fr 280px;
    gap: 1.5rem;
    align-items: start;
  }

  @media (max-width: 768px) {
    .content-grid {
      grid-template-columns: 1fr;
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
  }

  .section-title {
    font-size: 1rem;
    font-weight: 600;
    color: var(--color-gray-900, #111827);
    margin: 0 0 1rem;
    padding-bottom: 0.75rem;
    border-bottom: 1px solid var(--color-gray-100, #f3f4f6);
  }

  .details-grid {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 1rem;
  }

  .detail-item {
    display: flex;
    flex-direction: column;
    gap: 0.25rem;
  }

  .detail-item.full-width {
    grid-column: 1 / -1;
  }

  .detail-label {
    font-size: 0.75rem;
    font-weight: 500;
    color: var(--color-gray-500, #6b7280);
    text-transform: uppercase;
    letter-spacing: 0.05em;
  }

  .detail-value {
    font-size: 0.875rem;
    color: var(--color-gray-900, #111827);
    font-weight: 500;
  }

  .invoice-link-row {
    display: flex;
    align-items: center;
    gap: 1rem;
  }

  :global(.invoice-link) {
    font-size: 0.875rem;
    font-weight: 600;
    color: var(--color-primary-600, #2563eb);
    text-decoration: none;
  }

  :global(.invoice-link:hover) {
    text-decoration: underline;
  }

  .actions-list {
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
  }

  .modal-body {
    display: flex;
    flex-direction: column;
    gap: 1rem;
  }
</style>
