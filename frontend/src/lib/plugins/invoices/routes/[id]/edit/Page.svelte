<script lang="ts">
  import { locale, t, value } from '$lib/i18n';
  import { currencyOptions, dueDateFor, fromItems, isFilled, lineAmounts, newLine, noReferences, referencesOf, paymentTermOptions, termFor, toReferenceInput, toItems, totals, type FormLine } from '../../../form';
  import LineVat from '../../../components/LineVat.svelte';
  import InvoiceReferences from '../../../components/InvoiceReferences.svelte';
  import { onMount } from 'svelte';
  import { page } from '$lib/router';
  import { goto } from '$lib/router';
  import Button from '$lib/shared/components/forms/Button.svelte';
  import Input from '$lib/shared/components/forms/Input.svelte';
  import Select from '$lib/shared/components/forms/Select.svelte';
  import Textarea from '$lib/shared/components/forms/Textarea.svelte';
  import Card from '$lib/shared/components/layout/Card.svelte';
  import Spinner from '$lib/shared/components/display/Spinner.svelte';
  import Alert from '$lib/shared/components/display/Alert.svelte';
  import Badge from '$lib/shared/components/display/Badge.svelte';
  import { getCompany, getInvoiceById, updateInvoice, type Invoice } from '$lib/shared/api/invoices';
  import { getClients, type Client } from '$lib/shared/api/clients';
  import { toast } from '$lib/shared/stores/toast';

  const invoiceId = $page.params.id;

  let invoice: Invoice | null = null;
  let loading = true;
  let error: string | null = null;
  let submitting = false;
  let errors: Record<string, string> = {};

  // Client selector
  let clients: Client[] = [];
  let clientOptions: { value: string; label: string }[] = [];
  let loadingClients = false;

  // Form fields
  let clientId = '';
  let issueDate = '';
  let paymentTerm = 'net30';
  let dueDate = '';
  let currency = 'EUR';
  let vatCurrency = '';
  let references = noReferences();
  let notes = '';
  let terms = '';

  // Line items
  let lineItems: FormLine[] = [];

  $: isLocked = invoice !== null && invoice.status !== 'draft';


  function addLineItem() {
    if (isLocked) return;
    lineItems = [...lineItems, newLine(lineItems.at(-1)?.projectId)];
  }

  function removeLineItem(id: string) {
    if (isLocked || lineItems.length === 1) return;
    lineItems = lineItems.filter((l) => l.id !== id);
  }


  $: ({ subtotal, discount: discountTotal, tax: taxTotal, total: grandTotal } = totals(lineItems));

  function updateDueDate() {
    dueDate = dueDateFor(issueDate, paymentTerm) ?? dueDate;
  }

  function formatCurrency(value: number): string {
    return new Intl.NumberFormat(locale, { style: 'currency', currency }).format(value);
  }

  function getStatusVariant(status: string): 'green' | 'gray' | 'yellow' | 'red' | 'blue' {
    switch (status) {
      case 'paid':      return 'green';
      case 'sent':      return 'blue';
      case 'draft':     return 'gray';
      case 'overdue':   return 'red';
      case 'cancelled': return 'yellow';
      default:          return 'gray';
    }
  }

  function populateForm(inv: Invoice) {
    clientId   = inv.clientId;
    issueDate  = inv.issueDate.split('T')[0];
    dueDate    = inv.dueDate ? inv.dueDate.split('T')[0] : '';
    currency   = inv.currency;
    paymentTerm = termFor(issueDate, dueDate);
    notes      = inv.notes || '';
    terms      = inv.terms || '';

    references = referencesOf(inv);
    lineItems = fromItems(inv.items);

    if (!lineItems.length) lineItems = [newLine()];
  }

  function validate(): boolean {
    errors = {};
    if (!clientId) errors.clientId = t('Client is required');
    const validItems = lineItems.filter(isFilled);
    if (validItems.length === 0)
      errors.lineItems = t('At least one line item with a description and quantity is required');
    if (!issueDate) errors.issueDate = t('Issue date is required');
    if (dueDate && dueDate < issueDate) errors.dueDate = t('The due date cannot be before the issue date');
    return Object.keys(errors).length === 0;
  }

  async function handleSubmit() {
    if (isLocked || !validate()) return;
    submitting = true;
    try {
      // Projects belong to the client, so another client leaves them behind
      const lines = clientId === invoice?.clientId ? lineItems : lineItems.map((line) => ({ ...line, projectId: null }));
      await updateInvoice(invoiceId, { clientId, currency, issueDate, dueDate, notes, terms, ...toReferenceInput(references), items: toItems(lines) });
      toast.success(t('Invoice updated'));
      goto(`/invoices/${invoiceId}`);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t('Failed to update invoice'));
    } finally {
      submitting = false;
    }
  }

  onMount(async () => {
    // Whether VAT must also be stated in another currency; the server checks it when the invoice is sent
    getCompany().then((company) => {
      vatCurrency = company.address.country ? company.currency : '';
    }).catch(() => {});
    // Load invoice and clients in parallel
    const [invResult, clientsResult] = await Promise.allSettled([
      getInvoiceById(invoiceId),
      getClients({ pageSize: 200 })
    ]);

    if (invResult.status === 'fulfilled') {
      invoice = invResult.value;
      populateForm(invoice);
    } else {
      error = t('Failed to load invoice');
    }

    if (clientsResult.status === 'fulfilled') {
      clients = clientsResult.value.data;
      clientOptions = clients.map((c) => ({ value: c.id, label: c.name }));
    }

    loading = false;
  });
</script>

<svelte:head>
  <title>
    {invoice ? t('Edit {0}', invoice.invoiceNumber) : t('Edit Invoice')} | ERP System
  </title>
</svelte:head>

<div class="page-container">
  <button class="back-link" on:click={() => goto(`/invoices/${invoiceId}`)}>
    {t('← Back to Invoice')}
  </button>

  {#if loading}
    <div class="loading-container">
      <Spinner size="lg" />
      <p>{t('Loading invoice…')}</p>
    </div>
  {:else if error}
    <Alert variant="error">{error}</Alert>
    <div class="mt-4">
      <Button variant="secondary" on:click={() => goto('/invoices')}>{t('Back to Invoices')}</Button>
    </div>
  {:else if invoice}
    <div class="page-header">
      <div>
        <div class="title-row">
          <h1 class="page-title">{t('Edit Invoice')}</h1>
          <Badge variant={getStatusVariant(invoice.status)}>{value(invoice.status, 'f')}</Badge>
        </div>
        <p class="page-description">{invoice.invoiceNumber} · {invoice.clientName}</p>
      </div>
      <div class="header-actions">
        <Button variant="secondary" on:click={() => goto(`/invoices/${invoiceId}`)}>{t('Cancel')}</Button>
        {#if !isLocked}
          <Button variant="primary" loading={submitting} on:click={handleSubmit}>
            {t('Save Changes')}
          </Button>
        {/if}
      </div>
    </div>

    {#if isLocked}
      <Alert variant="warning">
        <strong>{t('Read-only:')}</strong> {t('This invoice has status')} <strong>{value(invoice.status, 'f')}</strong> {t('and cannot be edited. Only draft invoices can be modified.')}
        {#if invoice.status === 'sent' || invoice.status === 'overdue'}
          {t('To change it, cancel it and create a new one.')}
        {/if}
      </Alert>
    {/if}

    {#if errors.lineItems}
      <Alert variant="error">{errors.lineItems}</Alert>
    {/if}

    <div class="form-grid">
      <!-- Left column -->
      <div class="form-left">
        <Card>
          <h2 class="section-title">{t('Invoice Details')}</h2>
          <div class="fields-grid">
            <div class="field-full">
              <Select
                id="clientId"
                label={t('Client')}
                options={clientOptions}
                bind:value={clientId}
                placeholder={t('Select a client')}
                required
                disabled={isLocked}
                error={errors.clientId}
              />
            </div>

            <Select
              id="currency"
              label={t('Currency')}
              options={currencyOptions}
              bind:value={currency}
              disabled={isLocked}
            />

            <Input
              id="issueDate"
              error={errors.issueDate}
              label={t('Issue Date')}
              type="date"
              bind:value={issueDate}
              on:change={updateDueDate}
              disabled={isLocked}
            />

            <Select
              id="paymentTerm"
              label={t('Payment Terms')}
              options={paymentTermOptions}
              bind:value={paymentTerm}
              on:change={updateDueDate}
              disabled={isLocked}
            />

            <Input
              id="dueDate"
              error={errors.dueDate}
              label={t('Due Date')}
              type="date"
              bind:value={dueDate}
              on:change={() => (paymentTerm = termFor(issueDate, dueDate))}
              disabled={isLocked}
              helpText={t('Follows the payment terms until you change it')}
            />

          <InvoiceReferences bind:value={references} {currency} {vatCurrency} disabled={isLocked} />
          </div>
        </Card>

        <!-- Line items -->
        <Card>
          <div class="section-header">
            <h2 class="section-title">{t('Line Items')}</h2>
            {#if !isLocked}
              <Button variant="secondary" size="sm" on:click={addLineItem}>{t('+ Add Item')}</Button>
            {/if}
          </div>

          <div class="line-items-table-wrapper">
            <table class="line-items-table">
              <thead>
                <tr>
                  <th class="col-desc">{t('Description')}</th>
                  <th class="col-qty">{t('Qty')}</th>
                  <th class="col-price">{t('Unit Price')}</th>
                  <th class="col-disc">{t('Disc %')}</th>
                  <th class="col-tax">{t('VAT %')}</th>
                  <th class="col-total">{t('Total')}</th>
                  {#if !isLocked}<th class="col-action"></th>{/if}
                </tr>
              </thead>
              <tbody>
                {#each lineItems as item, index (item.id)}
                  <tr class="line-item-row">
                    <td class="col-desc">
                      {#if isLocked}
                        <span class="locked-cell">{item.description}</span>
                      {:else}
                        <input
                          class="cell-input"
                          type="text"
                          placeholder={t('Item description')}
                          bind:value={item.description}
                        />
                      {/if}
                    </td>
                    <td class="col-qty">
                      {#if isLocked}
                        <span class="locked-cell text-right">{item.quantity}</span>
                      {:else}
                        <input
                          class="cell-input text-right"
                          type="number"
                          min="0"
                          step="1"
                          bind:value={item.quantity}
                        />
                      {/if}
                    </td>
                    <td class="col-price">
                      {#if isLocked}
                        <span class="locked-cell text-right">{formatCurrency(item.unitPrice ?? 0)}</span>
                      {:else}
                        <input
                          class="cell-input text-right"
                          type="number"
                          min="0"
                          step="0.01"
                          bind:value={item.unitPrice}
                        />
                      {/if}
                    </td>
                    <td class="col-disc">
                      {#if isLocked}
                        <span class="locked-cell text-right">{item.discount}%</span>
                      {:else}
                        <input
                          class="cell-input text-right"
                          type="number"
                          min="0"
                          max="100"
                          step="0.1"
                          bind:value={item.discount}
                        />
                      {/if}
                    </td>
                    <td class="col-tax">
                      {#if isLocked}
                        <span class="locked-cell text-right">{item.taxRate}%</span>
                      {:else}
                        <input
                          class="cell-input text-right"
                          type="number"
                          min="0"
                          max="100"
                          step="0.1"
                          bind:value={item.taxRate}
                        />
                      {/if}
                    </td>
                    <td class="col-total text-right font-medium">
                      {formatCurrency(lineAmounts(item).total)}
                    </td>
                    {#if !isLocked}
                      <td class="col-action">
                        <button
                          type="button"
                          class="remove-btn"
                          disabled={lineItems.length === 1}
                          on:click={() => removeLineItem(item.id)}
                          aria-label={t('Remove line item')}
                        >×</button>
                      </td>
                    {/if}
                  </tr>
                <LineVat bind:line={lineItems[index]} columns={7} disabled={isLocked} />
              {/each}
              </tbody>
            </table>
          </div>

          <div class="totals-section">
            <div class="totals-grid">
              <span class="totals-label">{t('Subtotal')}</span>
              <span class="totals-value">{formatCurrency(subtotal)}</span>
              {#if discountTotal > 0}
                <span class="totals-label text-green-600">{t('Discount')}</span>
                <span class="totals-value text-green-600">−{formatCurrency(discountTotal)}</span>
              {/if}
              <span class="totals-label">{t('VAT')}</span>
              <span class="totals-value">{formatCurrency(taxTotal)}</span>
              <span class="totals-label grand-label">{t('Total')}</span>
              <span class="totals-value grand-value">{formatCurrency(grandTotal)}</span>
            </div>
          </div>
        </Card>
      </div>

      <!-- Right column -->
      <div class="form-right">
        <Card>
          <h2 class="section-title">{t('Notes & Terms')}</h2>
          <div class="fields-stack">
            <Textarea
              id="notes"
              label={t('Notes')}
              placeholder={t('Additional notes visible to the client…')}
              bind:value={notes}
              disabled={isLocked}
              rows={4}
            />
            <Textarea
              id="terms"
              label={t('Terms & Conditions')}
              placeholder={t('Payment terms, late fees, etc…')}
              bind:value={terms}
              disabled={isLocked}
              rows={4}
            />
          </div>
        </Card>

        <Card>
          <h2 class="section-title">{t('Summary')}</h2>
          <div class="summary-list">
            <div class="summary-row">
              <span>{t('Subtotal')}</span><span>{formatCurrency(subtotal)}</span>
            </div>
            {#if discountTotal > 0}
              <div class="summary-row text-green-700">
                <span>{t('Discount')}</span><span>−{formatCurrency(discountTotal)}</span>
              </div>
            {/if}
            <div class="summary-row">
              <span>{t('VAT')}</span><span>{formatCurrency(taxTotal)}</span>
            </div>
            <div class="summary-row summary-total-row">
              <span>{t('Total ({0})', currency)}</span><span>{formatCurrency(grandTotal)}</span>
            </div>
          </div>
        </Card>
      </div>
    </div>

    {#if !isLocked}
      <div class="bottom-actions">
        <Button variant="secondary" on:click={() => goto(`/invoices/${invoiceId}`)}>{t('Cancel')}</Button>
        <Button variant="primary" loading={submitting} on:click={handleSubmit}>{t('Save Changes')}</Button>
      </div>
    {/if}
  {/if}
</div>

<style>
  .page-container {
    padding: 1.5rem;
    max-width: 1200px;
    margin: 0 auto;
    display: flex;
    flex-direction: column;
    gap: 1.5rem;
  }

  .back-link {
    background: none;
    border: none;
    cursor: pointer;
    color: #6b7280;
    font-size: 0.875rem;
    padding: 0;
    display: inline-flex;
    align-items: center;
    gap: 0.25rem;
    transition: color 0.15s;
  }

  .back-link:hover { color: #111827; }

  .loading-container {
    display: flex;
    flex-direction: column;
    align-items: center;
    padding: 3rem;
    gap: 1rem;
    color: #6b7280;
  }

  .page-header {
    display: flex;
    justify-content: space-between;
    align-items: flex-start;
  }

  .title-row {
    display: flex;
    align-items: center;
    gap: 0.75rem;
    margin-bottom: 0.25rem;
  }

  .page-title {
    font-size: 1.75rem;
    font-weight: 700;
    color: #111827;
    margin: 0;
  }

  .page-description {
    color: #6b7280;
    margin: 0;
  }

  .header-actions {
    display: flex;
    gap: 0.75rem;
  }

  .form-grid {
    display: grid;
    grid-template-columns: 1fr 320px;
    gap: 1.5rem;
    align-items: start;
  }

  @media (max-width: 900px) {
    .form-grid { grid-template-columns: 1fr; }
  }

  .form-left,
  .form-right {
    display: flex;
    flex-direction: column;
    gap: 1.5rem;
  }

  .section-title {
    font-size: 1rem;
    font-weight: 600;
    color: #111827;
    margin: 0 0 1rem 0;
  }

  .section-header {
    display: flex;
    justify-content: space-between;
    align-items: center;
    margin-bottom: 1rem;
  }

  .section-header .section-title { margin: 0; }

  .fields-grid {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 1rem;
  }

  .field-full { grid-column: 1 / -1; }
  .fields-stack { display: flex; flex-direction: column; gap: 1rem; }

  /* Line items table */
  .line-items-table-wrapper { overflow-x: auto; }

  .line-items-table {
    width: 100%;
    border-collapse: collapse;
    font-size: 0.875rem;
  }

  .line-items-table thead tr { border-bottom: 2px solid #e5e7eb; }

  .line-items-table th {
    padding: 0.5rem 0.5rem;
    text-align: left;
    font-weight: 600;
    color: #6b7280;
    font-size: 0.75rem;
    text-transform: uppercase;
    letter-spacing: 0.03em;
  }

  .line-item-row { border-bottom: 1px solid #f3f4f6; }

  .line-item-row td {
    padding: 0.375rem 0.25rem;
    vertical-align: middle;
  }

  .col-desc  { width: 35%; }
  .col-qty   { width: 8%; }
  .col-price { width: 13%; }
  .col-disc  { width: 10%; }
  .col-tax   { width: 10%; }
  .col-total { width: 14%; padding-right: 0.5rem; }
  .col-action{ width: 5%; text-align: center; }

  .cell-input {
    width: 100%;
    border: 1px solid #e5e7eb;
    border-radius: 0.375rem;
    padding: 0.375rem 0.5rem;
    font-size: 0.875rem;
    color: #111827;
    background: #fff;
    transition: border-color 0.15s;
    box-sizing: border-box;
  }

  .cell-input:focus {
    outline: none;
    border-color: #6366f1;
    box-shadow: 0 0 0 2px rgba(99, 102, 241, 0.15);
  }

  .locked-cell {
    display: block;
    padding: 0.375rem 0.25rem;
    color: #374151;
    font-size: 0.875rem;
  }

  .text-right { text-align: right; }
  .font-medium { font-weight: 500; }

  .remove-btn {
    background: none;
    border: none;
    cursor: pointer;
    color: #9ca3af;
    font-size: 1.25rem;
    line-height: 1;
    padding: 0.25rem;
    border-radius: 0.25rem;
    transition: color 0.1s, background-color 0.1s;
  }

  .remove-btn:hover:not(:disabled) {
    color: #ef4444;
    background-color: #fee2e2;
  }

  .remove-btn:disabled { opacity: 0.3; cursor: not-allowed; }

  /* Totals */
  .totals-section {
    display: flex;
    justify-content: flex-end;
    margin-top: 1rem;
    padding-top: 1rem;
    border-top: 1px solid #e5e7eb;
  }

  .totals-grid {
    display: grid;
    grid-template-columns: auto auto;
    gap: 0.35rem 1.5rem;
    text-align: right;
    font-size: 0.875rem;
  }

  .totals-label { color: #6b7280; text-align: left; }
  .totals-value { font-weight: 500; color: #111827; }

  .grand-label {
    font-weight: 700;
    color: #111827;
    font-size: 1rem;
    padding-top: 0.5rem;
    border-top: 2px solid #e5e7eb;
  }

  .grand-value {
    font-weight: 700;
    color: #111827;
    font-size: 1.1rem;
    padding-top: 0.5rem;
    border-top: 2px solid #e5e7eb;
  }

  /* Side summary card */
  .summary-list { display: flex; flex-direction: column; gap: 0.5rem; }

  .summary-row {
    display: flex;
    justify-content: space-between;
    font-size: 0.875rem;
    color: #374151;
  }

  .summary-total-row {
    font-weight: 700;
    font-size: 1rem;
    color: #111827;
    padding-top: 0.5rem;
    border-top: 2px solid #e5e7eb;
    margin-top: 0.25rem;
  }

  .bottom-actions {
    display: flex;
    justify-content: flex-end;
    gap: 0.75rem;
    padding-top: 1.5rem;
    border-top: 1px solid #e5e7eb;
  }
</style>
