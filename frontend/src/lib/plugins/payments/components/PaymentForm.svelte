<script lang="ts">
  import { t } from '$lib/i18n';
  import { createEventDispatcher } from 'svelte';
  import Button from '$lib/shared/components/forms/Button.svelte';
  import Input from '$lib/shared/components/forms/Input.svelte';
  import Select from '$lib/shared/components/forms/Select.svelte';
  import Alert from '$lib/shared/components/display/Alert.svelte';
  import { methodOptions } from '$lib/plugins/payments/methods';
  import { errorMessage } from '$lib/shared/api';
  import type { Invoice } from '$lib/shared/api/invoices';
  import { createPayment, type Payment, type PaymentMethod } from '$lib/shared/api/payments';

  /** The invoice that is paid. */
  export let invoice: Invoice;

  const dispatch = createEventDispatcher<{ saved: Payment; cancel: void }>();

  let amount = '';
  let method: PaymentMethod = 'bank_transfer';
  let paidAt = new Date().toISOString().split('T')[0];
  let notes = '';
  let error = '';
  let saving = false;

  $: reset(invoice.id, invoice.amountDue);

  function reset(_id: string, due: number) {
    amount = String(due);
    error = '';
  }

  async function save() {
    const value = Number(amount);
    if (!(value > 0)) {
      error = t('Enter an amount above 0');
      return;
    }
    if (value > invoice.amountDue) {
      error = t('Only {0} {1} is due', invoice.amountDue, invoice.currency);
      return;
    }
    saving = true;
    error = '';
    try {
      const online = method === 'stripe';
      dispatch('saved', await createPayment({ invoiceId: invoice.id, amount: value, method, notes, paidAt: online ? undefined : paidAt }));
    } catch (err) {
      error = errorMessage(err, t('Failed to record payment'));
    } finally {
      saving = false;
    }
  }
</script>

<form class="flex flex-col gap-4" on:submit|preventDefault={save}>
  {#if error}
    <Alert variant="error">{error}</Alert>
  {/if}
  <Input
    id="paymentAmount"
    label={t('Amount ({0})', invoice.currency)}
    type="number"
    min="0.01"
    step="0.01"
    required
    bind:value={amount}
    helpText={t('Due: {0}', invoice.amountDue)}
  />
  <Select id="paymentMethod" label={t('Payment Method')} options={methodOptions} bind:value={method} />
  {#if method === 'stripe'}
    <p class="text-sm text-gray-500">{t('Opens a payment page that you can send to the client. The invoice is paid once Stripe confirms it.')}</p>
  {:else}
    <Input id="paymentDate" label={t('Payment Date')} type="date" required bind:value={paidAt} />
  {/if}
  <Input id="paymentNote" label={t('Note (optional)')} placeholder={t('Reference number, memo…')} bind:value={notes} />
  <div class="flex justify-end gap-3">
    <Button variant="secondary" disabled={saving} on:click={() => dispatch('cancel')}>{t('Cancel')}</Button>
    <Button type="submit" loading={saving}>{method === 'stripe' ? t('Open Payment Page') : t('Record Payment')}</Button>
  </div>
</form>
