<script lang="ts">
  import { locale, t } from '$lib/i18n';
  import { loadAll } from '$lib/shared/utils/files';
  import { clientOptions as loadClients, type Option } from '$lib/shared/utils/options';
  import { getProducts, type Product } from '$lib/shared/api/products';
  import { errorMessage } from '$lib/shared/api';
  import { onMount } from 'svelte';
  import { goto, page } from '$lib/router';
  import ProjectPicker from '$lib/plugins/time/components/ProjectPicker.svelte';
  import Button from '$lib/shared/components/forms/Button.svelte';
  import Input from '$lib/shared/components/forms/Input.svelte';
  import Select from '$lib/shared/components/forms/Select.svelte';
  import Textarea from '$lib/shared/components/forms/Textarea.svelte';
  import Card from '$lib/shared/components/layout/Card.svelte';
  import Alert from '$lib/shared/components/display/Alert.svelte';
  import Spinner from '$lib/shared/components/display/Spinner.svelte';
  import { createOrder } from '$lib/shared/api/orders';

  interface LineItemDraft {
    /** Empty for a line that is not in the catalogue */
    productId: string;
    productName: string;
    quantityStr: string;
    unitPriceStr: string;
  }

  let clientOptions: Option[] = [];
  let products: Product[] = [];
  let taxRate = '0';
  let clientsLoading = true;

  let selectedClientId = '';
  let projectId = $page.url.searchParams.get('projectId') ?? '';
  let shippingStreet = '';
  let shippingCity = '';
  let shippingState = '';
  let shippingPostalCode = '';
  let shippingCountry = '';
  let notes = '';

  let lineItems: LineItemDraft[] = [{ productId: '', productName: '', quantityStr: '1', unitPriceStr: '0' }];

  let submitting = false;
  let error: string | null = null;

  $: productOptions = [
    { value: '', label: t('Other (type a name)') },
    ...products.map((p) => ({ value: p.id, label: `${p.sku} · ${p.name}${p.trackStock ? ` (${t('{0} available', p.availableQuantity)})` : ''}` }))
  ];
  $: tax = (subtotal * (parseFloat(taxRate) || 0)) / 100;

  $: subtotal = lineItems.reduce((sum, item) => {
    const qty = parseFloat(item.quantityStr) || 0;
    const price = parseFloat(item.unitPriceStr) || 0;
    return sum + qty * price;
  }, 0);

  function formatCurrency(amount: number): string {
    return new Intl.NumberFormat(locale, { style: 'currency', currency: 'USD' }).format(amount);
  }

  function addLineItem() {
    lineItems = [...lineItems, { productId: '', productName: '', quantityStr: '1', unitPriceStr: '0' }];
  }

  const currentPrice = (product: Product) => product.salePrice ?? product.price;

  function chooseProduct(index: number) {
    const product = products.find((p) => p.id === lineItems[index].productId);
    lineItems[index].productName = product?.name ?? '';
    lineItems[index].unitPriceStr = product ? String(currentPrice(product)) : '0';
  }

  function removeLineItem(index: number) {
    lineItems = lineItems.filter((_, i) => i !== index);
  }

  function validate(): string | null {
    if (!selectedClientId) return t('Please select a client');
    if (lineItems.length === 0) return t('Please add at least one item');
    for (let i = 0; i < lineItems.length; i++) {
      const item = lineItems[i];
      const qty = parseFloat(item.quantityStr);
      const price = parseFloat(item.unitPriceStr);
      if (!item.productName.trim()) return t('Item {0}: product name is required', i + 1);
      if (!Number.isInteger(qty) || qty <= 0) return t('Item {0}: quantity must be a whole number above 0', i + 1);
      if (isNaN(price) || price <= 0) return t('Item {0}: unit price must be greater than 0', i + 1);
    }
    return null;
  }

  async function handleSubmit() {
    const validationError = validate();
    if (validationError) {
      error = validationError;
      return;
    }

    submitting = true;
    error = null;
    try {
      const items = lineItems.map((item) => {
        const quantity = parseFloat(item.quantityStr);
        const unitPrice = parseFloat(item.unitPriceStr);
        const product = products.find((p) => p.id === item.productId);
        if (!product) return { productName: item.productName.trim(), quantity, unitPrice };
        // Without a price the server uses the current one, including volume prices
        return { productId: product.id, quantity, unitPrice: unitPrice === currentPrice(product) ? undefined : unitPrice };
      });

      const shippingAddress =
        shippingStreet || shippingCity
          ? {
              street: shippingStreet,
              city: shippingCity,
              state: shippingState,
              postalCode: shippingPostalCode,
              country: shippingCountry
            }
          : undefined;

      const newOrder = await createOrder({
        clientId: selectedClientId,
        items,
        shippingAddress,
        taxRate: parseFloat(taxRate) || 0,
        notes: notes.trim() || undefined,
        projectId: projectId || undefined
      });

      goto(`/orders/${newOrder.id}`);
    } catch (e) {
      error = errorMessage(e, t('Failed to create order'));
    } finally {
      submitting = false;
    }
  }

  onMount(async () => {
    try {
      [clientOptions, products] = await Promise.all([
        loadClients(),
        loadAll((page, pageSize) => getProducts({ page, pageSize, status: 'active', includeVariants: true, sortBy: 'name', sortOrder: 'asc' }))
      ]);
    } catch (e) {
      error = errorMessage(e, t('Failed to load clients and products'));
    } finally {
      clientsLoading = false;
    }
  });
</script>

<div class="page-container">
  <div class="page-header">
    <div>
      <Button variant="ghost" size="sm" on:click={() => goto('/orders')}>{t('← Back to Orders')}</Button>
      <h1 class="page-title">{t('New Order')}</h1>
    </div>
  </div>

  {#if error}
    <Alert variant="error" dismissible on:dismiss={() => (error = null)}>{error}</Alert>
  {/if}

  <div class="form-grid">
    <div class="main-col">
      <!-- Client Selection -->
      <Card>
        <h2 class="section-title">{t('Customer')}</h2>
        {#if clientsLoading}
          <div class="inline-spinner"><Spinner size="lg" /></div>
        {:else}
          <Select
            id="client"
            label={t('Client *')}
            options={clientOptions}
            bind:value={selectedClientId}
          />
        {/if}
        <div class="mt-4"><ProjectPicker bind:value={projectId} bind:clientId={selectedClientId} /></div>
      </Card>

      <!-- Line Items -->
      <Card>
        <div class="section-header">
          <h2 class="section-title">{t('Order Items')}</h2>
          <Button variant="secondary" size="sm" on:click={addLineItem}>{t('+ Add Item')}</Button>
        </div>

        <div class="line-items">
          <div class="line-items-header">
            <span class="col-product">{t('Product')}</span>
            <span class="col-qty">{t('Qty')}</span>
            <span class="col-price">{t('Unit Price')}</span>
            <span class="col-total">{t('Total')}</span>
            <span class="col-action"></span>
          </div>

          {#each lineItems as item, i (i)}
            <div class="line-item-row">
              <div class="col-product">
                <Select id="product-{i}" options={productOptions} bind:value={item.productId} on:change={() => chooseProduct(i)} />
                {#if !item.productId}
                  <Input id="product-name-{i}" placeholder={t('Product name')} bind:value={item.productName} class="mt-2" />
                {/if}
              </div>
              <div class="col-qty">
                <Input
                  id="qty-{i}"
                  label=""
                  type="number"
                  placeholder="1"
                  bind:value={item.quantityStr}
                />
              </div>
              <div class="col-price">
                <Input
                  id="price-{i}"
                  label=""
                  type="number"
                  placeholder="0.00"
                  bind:value={item.unitPriceStr}
                />
              </div>
              <div class="col-total line-total">
                {formatCurrency((parseFloat(item.quantityStr) || 0) * (parseFloat(item.unitPriceStr) || 0))}
              </div>
              <div class="col-action">
                {#if lineItems.length > 1}
                  <button
                    class="remove-btn"
                    type="button"
                    on:click={() => removeLineItem(i)}
                    aria-label={t('Remove item')}
                  >
                    ✕
                  </button>
                {/if}
              </div>
            </div>
          {/each}

          <div class="subtotal-row">
            <span class="subtotal-label">{t('Subtotal')}</span>
            <span class="subtotal-value">{formatCurrency(subtotal)}</span>
          </div>
        </div>
      </Card>

      <!-- Notes -->
      <Card>
        <h2 class="section-title">{t('Order Notes')}</h2>
        <Textarea
          id="notes"
          label=""
          placeholder={t('Add any special instructions or notes...')}
          bind:value={notes}
          rows={3}
        />
      </Card>
    </div>

    <div class="side-col">
      <!-- Shipping Address -->
      <Card>
        <h2 class="section-title">{t('Shipping Address')}</h2>
        <div class="address-fields">
          <Input id="street" label={t('Street')} type="text" placeholder={t('123 Main St')} bind:value={shippingStreet} />
          <div class="two-col">
            <Input id="city" label={t('City')} type="text" placeholder={t('City')} bind:value={shippingCity} />
            <Input id="state" label={t('State')} type="text" placeholder={t('State')} bind:value={shippingState} />
          </div>
          <div class="two-col">
            <Input id="postal" label={t('Postal Code')} type="text" placeholder="12345" bind:value={shippingPostalCode} />
            <Input id="country" label={t('Country')} type="text" placeholder={t('US')} bind:value={shippingCountry} />
          </div>
        </div>
      </Card>

      <!-- Summary & Submit -->
      <Card>
        <h2 class="section-title">{t('Order Summary')}</h2>
        <div class="summary-rows">
          <div class="summary-row">
            <span>{t('Items')}</span>
            <span>{lineItems.length}</span>
          </div>
          <div class="summary-row total-row">
            <span>{t('Subtotal')}</span>
            <span>{formatCurrency(subtotal)}</span>
          </div>
        </div>
        <div class="mt-4">
          <Input id="taxRate" label={t('Tax %')} type="number" min="0" max="100" step="0.1" bind:value={taxRate} />
        </div>
        <div class="summary-rows mt-4">
          <div class="summary-row"><span>{t('Tax')}</span><span>{formatCurrency(tax)}</span></div>
          <div class="summary-row total-row"><span>{t('Total')}</span><span>{formatCurrency(subtotal + tax)}</span></div>
        </div>
        <p class="text-sm text-gray-500 mt-2">{t('Volume prices are applied when the order is created. Stock is reserved when it is confirmed.')}</p>
        <div class="form-actions">
          <Button
            variant="primary"
            on:click={handleSubmit}
            loading={submitting}
            disabled={submitting}
          >
            {t('Create Order')}
          </Button>
          <Button variant="ghost" on:click={() => goto('/orders')} disabled={submitting}>
            {t('Cancel')}
          </Button>
        </div>
      </Card>
    </div>
  </div>
</div>

<style>
  .page-container {
    padding: 1.5rem;
    max-width: 1100px;
    margin: 0 auto;
    display: flex;
    flex-direction: column;
    gap: 1.5rem;
  }

  .page-header {
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
  }

  .page-title {
    font-size: 1.5rem;
    font-weight: 700;
    color: var(--color-gray-900, #111827);
    margin: 0.25rem 0 0;
  }

  .form-grid {
    display: grid;
    grid-template-columns: 1fr 300px;
    gap: 1.5rem;
    align-items: start;
  }

  @media (max-width: 768px) {
    .form-grid {
      grid-template-columns: 1fr;
    }
  }

  .main-col, .side-col {
    display: flex;
    flex-direction: column;
    gap: 1.5rem;
  }

  .side-col {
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

  .section-header {
    display: flex;
    align-items: center;
    justify-content: space-between;
    margin-bottom: 1rem;
    padding-bottom: 0.75rem;
    border-bottom: 1px solid var(--color-gray-100, #f3f4f6);
  }

  .section-header .section-title {
    margin: 0;
    padding: 0;
    border: none;
  }

  .inline-spinner {
    display: flex;
    justify-content: center;
    padding: 1rem;
  }

  .line-items {
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
  }

  .line-items-header {
    display: grid;
    grid-template-columns: 1fr 80px 100px 100px 36px;
    gap: 0.5rem;
    font-size: 0.75rem;
    font-weight: 600;
    color: var(--color-gray-500, #6b7280);
    text-transform: uppercase;
    letter-spacing: 0.05em;
    padding: 0 0 0.25rem;
  }

  .line-item-row {
    display: grid;
    grid-template-columns: 1fr 80px 100px 100px 36px;
    gap: 0.5rem;
    align-items: center;
  }

  .col-product { flex: 1; }
  .col-qty { width: 80px; }
  .col-price { width: 100px; }

  .line-total {
    font-size: 0.875rem;
    font-weight: 600;
    color: var(--color-gray-800, #1f2937);
    display: flex;
    align-items: center;
    justify-content: flex-end;
  }

  .col-action {
    display: flex;
    align-items: center;
    justify-content: center;
  }

  .remove-btn {
    width: 28px;
    height: 28px;
    border: none;
    background: none;
    cursor: pointer;
    color: var(--color-gray-400, #9ca3af);
    font-size: 0.875rem;
    border-radius: 0.25rem;
    display: flex;
    align-items: center;
    justify-content: center;
    transition: color 0.15s, background-color 0.15s;
  }

  .remove-btn:hover {
    color: #dc2626;
    background-color: #fee2e2;
  }

  .subtotal-row {
    display: flex;
    justify-content: space-between;
    align-items: center;
    padding: 0.75rem 0 0;
    margin-top: 0.5rem;
    border-top: 1px solid var(--color-gray-100, #f3f4f6);
    font-size: 0.875rem;
    font-weight: 600;
    color: var(--color-gray-900, #111827);
  }

  .address-fields {
    display: flex;
    flex-direction: column;
    gap: 0.75rem;
  }

  .two-col {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 0.75rem;
  }

  .summary-rows {
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
    margin-bottom: 1rem;
  }

  .summary-row {
    display: flex;
    justify-content: space-between;
    font-size: 0.875rem;
    color: var(--color-gray-600, #4b5563);
  }

  .total-row {
    font-weight: 700;
    font-size: 1rem;
    color: var(--color-gray-900, #111827);
    padding-top: 0.5rem;
    border-top: 1px solid var(--color-gray-100, #f3f4f6);
  }

  .form-actions {
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
  }
</style>
