<script lang="ts">
  import { decimal, t, value } from '$lib/i18n';
  import { onMount } from 'svelte';
  import { goto, page } from '$lib/router';
  import Select from '$lib/shared/components/forms/Select.svelte';
  import Card from '$lib/shared/components/layout/Card.svelte';
  import Alert from '$lib/shared/components/display/Alert.svelte';
  import Spinner from '$lib/shared/components/display/Spinner.svelte';
  import PaymentForm from '$lib/plugins/payments/components/PaymentForm.svelte';
  import { errorMessage } from '$lib/shared/api';
  import { getInvoices, type Invoice } from '$lib/shared/api/invoices';
  import { toast } from '$lib/shared/stores/toast';
  import { loadAll } from '$lib/shared/utils/files';

  let invoices: Invoice[] = [];
  let invoiceId = $page.url.searchParams.get('invoice') ?? '';
  let loading = true;
  let error = '';

  $: invoice = invoices.find((i) => i.id === invoiceId);
  $: options = invoices.map((i) => ({
    value: i.id,
    label: `${i.invoiceNumber} · ${i.clientName} · ${t('{0} due', `${decimal(i.amountDue)} ${i.currency}`)}${i.status === 'overdue' ? ` (${value('overdue', 'f')})` : ''}`
  }));

  onMount(async () => {
    try {
      const open = (status: 'overdue' | 'sent') => loadAll((page, pageSize) => getInvoices({ status, page, pageSize }));
      invoices = (await Promise.all([open('overdue'), open('sent')])).flat();
    } catch (err) {
      error = errorMessage(err, t('Failed to load invoices'));
    } finally {
      loading = false;
    }
  });
</script>

<svelte:head>
  <title>{t('New Payment')} | ERP System</title>
</svelte:head>

<div class="page-container">
  <h1 class="page-title">{t('New Payment')}</h1>
  <p class="page-description">{t('Record money received for an invoice, or open an online payment')}</p>
  {#if error}
    <Alert variant="error">{error}</Alert>
  {/if}
  <Card>
    {#if loading}
      <Spinner size="lg" />
    {:else}
      <div class="form">
        <Select
          id="invoice"
          label={t('Invoice')}
          required
          {options}
          bind:value={invoiceId}
          placeholder={invoices.length ? t('Select an invoice') : t('No invoice is waiting for payment')}
        />
        {#if invoice}
          <PaymentForm
            {invoice}
            on:cancel={() => goto('/payments')}
            on:saved={(event) => {
              toast.success(event.detail.checkoutUrl ? 'Payment page opened' : 'Payment recorded');
              goto(`/payments/${event.detail.id}`);
            }}
          />
        {/if}
      </div>
    {/if}
  </Card>
</div>

<style>
  .page-container { max-width: 720px; margin: 0 auto; padding: 1.5rem; }
  .page-title { font-size: 1.5rem; font-weight: 700; }
  .page-description { color: #6b7280; margin-bottom: 1.5rem; }
  .form { display: flex; flex-direction: column; gap: 1rem; }
</style>
