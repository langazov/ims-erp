<script lang="ts">
  import { can } from '$lib/shared/stores/permissions';
  import { decimal, locale, t, value } from '$lib/i18n';
  import { toast } from '$lib/shared/stores/toast';
  import { errorMessage } from '$lib/shared/api';
  import { onMount } from 'svelte';
  import { page } from '$lib/router';
  import { goto } from '$lib/router';
  import Button from '$lib/shared/components/forms/Button.svelte';
  import Input from '$lib/shared/components/forms/Input.svelte';
  import Select from '$lib/shared/components/forms/Select.svelte';
  import Card from '$lib/shared/components/layout/Card.svelte';
  import Table from '$lib/shared/components/data/Table.svelte';
  import Badge from '$lib/shared/components/display/Badge.svelte';
  import Spinner from '$lib/shared/components/display/Spinner.svelte';
  import Alert from '$lib/shared/components/display/Alert.svelte';
  import Modal from '$lib/shared/components/layout/Modal.svelte';
  import { changePrice, deleteTier, getPricing, saveTier, type PriceChange, type PriceTier, type Pricing, type Product } from '$lib/shared/api/products';

  const productId = $page.params.id;



  let product: Product | null = null;
  let priceHistory: PriceChange[] = [];
  let pricingTiers: PriceTier[] = [];
  let loading = true;
  let error: string | null = null;
  let saving = false;

  // Modals
  let showUpdatePriceModal = false;
  let showAddTierModal = false;
  let showEditTierModal = false;
  let showDeleteTierModal = false;
  let selectedTier: PriceTier | null = null;

  // Form fields
  let newPrice = '';
  let newCost = '';
  let priceType: 'base' | 'sale' = 'base';
  let saleStartDate = '';
  let saleEndDate = '';

  // Tier form fields
  let tierName = '';
  let tierMinQty = '';
  let tierPrice = '';

  const columns = [
    { key: 'type', label: t('Type'), sortable: true },
    { key: 'price', label: t('Price'), sortable: true },
    { key: 'oldPrice', label: t('Previous'), sortable: true },
    { key: 'period', label: t('Period'), sortable: false },
    { key: 'createdAt', label: t('Date'), sortable: true },
    { key: 'createdBy', label: t('By'), sortable: false }
  ];

  function show(pricing: Pricing) {
    ({ product, history: priceHistory, tiers: pricingTiers } = pricing);
  }

  async function loadData() {
    error = null;
    try {
      show(await getPricing(productId));
    } catch (err) {
      error = errorMessage(err, t('Failed to load pricing data'));
    } finally {
      loading = false;
    }
  }

  /** Returns false if the change failed. */
  async function change(action: () => Promise<Pricing>, done: string, failed: string): Promise<boolean> {
    saving = true;
    try {
      show(await action());
      toast.success(done);
      return true;
    } catch (err) {
      toast.error(errorMessage(err, failed));
      return false;
    } finally {
      saving = false;
    }
  }

  function formatCurrency(value: number): string {
    return new Intl.NumberFormat(locale, {
      style: 'currency',
      currency: 'USD'
    }).format(value);
  }

  function formatDate(dateStr: string): string {
    return new Date(dateStr).toLocaleDateString(locale, {
      year: 'numeric',
      month: 'short',
      day: 'numeric'
    });
  }

  function getTypeBadgeVariant(type: string): 'blue' | 'green' | 'purple' | 'yellow' {
    switch (type) {
      case 'base': return 'blue';
      case 'sale': return 'green';
      case 'wholesale': return 'purple';
      case 'tier': return 'yellow';
      default: return 'blue';
    }
  }

  function calculateMargin(): number {
    if (!product) return 0;
    const price = product.salePrice ?? product.price;
    const cost = product.cost ?? 0;
    if (price === 0) return 0;
    return ((price - cost) / price) * 100;
  }

  function handleBack() {
    goto(`/products/${productId}`);
  }

  function openUpdatePriceModal() {
    newPrice = String(product?.price ?? '');
    newCost = String(product?.cost ?? '');
    priceType = 'base';
    saleStartDate = '';
    saleEndDate = '';
    showUpdatePriceModal = true;
  }

  function openAddTierModal() {
    tierName = '';
    tierMinQty = '';
    tierPrice = '';
    showAddTierModal = true;
  }

  function openEditTierModal(tier: PriceTier) {
    selectedTier = tier;
    tierName = tier.name;
    tierMinQty = tier.minQuantity.toString();
    tierPrice = String(tier.price);
    showEditTierModal = true;
  }

  function openDeleteTierModal(tier: PriceTier) {
    selectedTier = tier;
    showDeleteTierModal = true;
  }

  async function handleUpdatePrice() {
    const update = () =>
      changePrice(productId, {
        type: priceType,
        price: Number(newPrice),
        cost: $can('product:cost') ? Number(newCost) || 0 : undefined,
        ...(priceType === 'sale' ? { startDate: saleStartDate, endDate: saleEndDate } : {})
      });
    if (await change(update, t('Price updated'), t('Failed to update price'))) showUpdatePriceModal = false;
  }

  async function handleAddTier() {
    const add = () => saveTier(productId, { name: tierName.trim(), minQuantity: parseInt(tierMinQty, 10) || 0, price: Number(tierPrice) });
    if (await change(add, t('Tier added'), t('Failed to add tier'))) showAddTierModal = false;
  }

  async function handleUpdateTier() {
    const { id } = selectedTier!;
    const update = () => saveTier(productId, { id, name: tierName.trim(), minQuantity: parseInt(tierMinQty, 10) || 0, price: Number(tierPrice) });
    if (await change(update, t('Tier saved'), t('Failed to update tier'))) showEditTierModal = false;
  }

  async function handleDeleteTier() {
    if (await change(() => deleteTier(productId, selectedTier!.id), t('Tier deleted'), t('Failed to delete tier'))) showDeleteTierModal = false;
  }

  onMount(() => {
    loadData();
  });
</script>

<svelte:head>
  <title>{product ? `${product.name} - ${t('Pricing')}` : t('Product Pricing')} | ERP System</title>
</svelte:head>

<div class="page-container">
  {#if loading}
    <div class="loading-container">
      <Spinner size="lg" />
      <p>{t('Loading pricing data...')}</p>
    </div>
  {:else if error}
    <div class="error-container">
      <Alert variant="error">{error}</Alert>
      <Button variant="secondary" on:click={() => goto('/products')}>
        {t('Back to Products')}
      </Button>
    </div>
  {:else if product}
    <div class="page-header">
      <div class="header-content">
        <div class="header-nav">
          <Button variant="ghost" size="sm" on:click={handleBack}>
            {t('← Back to Product')}
          </Button>
        </div>
        <h1 class="page-title">{product.name}</h1>
        <p class="page-description">{t('Manage pricing and price history')}</p>
      </div>
      <div class="header-actions">
        <Button needs="product:write" variant="primary" on:click={openUpdatePriceModal}>
          {t('Update Price')}
        </Button>
      </div>
    </div>

    <div class="stats-grid">
      <Card class="stat-card">
        <div class="stat-icon blue">
          <svg class="w-6 h-6" fill="none" stroke="currentColor" viewBox="0 0 24 24">
            <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M12 8c-1.657 0-3 .895-3 2s1.343 2 3 2 3 .895 3 2-1.343 2-3 2m0-8c1.11 0 2.08.402 2.599 1M12 8V7m0 1v8m0 0v1m0-1c-1.11 0-2.08-.402-2.599-1M21 12a9 9 0 11-18 0 9 9 0 0118 0z" />
          </svg>
        </div>
        <div class="stat-content">
          <span class="stat-label">{t('Current Price')}</span>
          <span class="stat-value">{formatCurrency(product.salePrice ?? product.price)}</span>
        </div>
      </Card>

      {#if product.cost !== undefined}<Card class="stat-card">
        <div class="stat-icon green">
          <svg class="w-6 h-6" fill="none" stroke="currentColor" viewBox="0 0 24 24">
            <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M13 7h8m0 0v8m0-8l-8 8-4-4-6 6" />
          </svg>
        </div>
        <div class="stat-content">
          <span class="stat-label">{t('Margin')}</span>
          <span class="stat-value">{decimal(calculateMargin(), 1)}%</span>
        </div>
      </Card>{/if}

      {#if product.cost !== undefined}<Card class="stat-card">
        <div class="stat-icon purple">
          <svg class="w-6 h-6" fill="none" stroke="currentColor" viewBox="0 0 24 24">
            <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M9 7h6m0 10v-3m-3 3h.01M9 17h.01M9 14h.01M12 14h.01M15 11h.01M12 11h.01M9 11h.01M7 21h10a2 2 0 002-2V5a2 2 0 00-2-2H7a2 2 0 00-2 2v14a2 2 0 002 2z" />
          </svg>
        </div>
        <div class="stat-content">
          <span class="stat-label">{t('Cost')}</span>
          <span class="stat-value">{formatCurrency(product.cost)}</span>
        </div>
      </Card>{/if}

      <Card class="stat-card">
        <div class="stat-icon yellow">
          <svg class="w-6 h-6" fill="none" stroke="currentColor" viewBox="0 0 24 24">
            <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M12 8v4l3 3m6-3a9 9 0 11-18 0 9 9 0 0118 0z" />
          </svg>
        </div>
        <div class="stat-content">
          <span class="stat-label">{t('Last Updated')}</span>
          <span class="stat-value text-sm">{formatDate(product.updatedAt)}</span>
        </div>
      </Card>
    </div>

    <div class="content-grid">
      <Card>
        <div class="section-header">
          <h2 class="section-title">{t('Price History')}</h2>
        </div>
        {#if priceHistory.length === 0}
          <p class="empty-text">{t('No price history available')}</p>
        {:else}
          <Table {columns}>
            <tbody>
              {#each priceHistory as entry}
                <tr>
                  <td>
                    <Badge variant={getTypeBadgeVariant(entry.type)}>
                      {value(entry.type, 'f')}
                    </Badge>
                  </td>
                  <td class="font-medium">{formatCurrency(entry.price)}</td>
                  <td class="text-gray-500">
                    {entry.oldPrice ? formatCurrency(entry.oldPrice) : '-'}
                  </td>
                  <td>
                    {#if entry.startDate || entry.endDate}
                      {entry.startDate ? formatDate(entry.startDate) : 'now'} - {entry.endDate ? formatDate(entry.endDate) : 'open'}
                    {:else}
                      -
                    {/if}
                  </td>
                  <td>{formatDate(entry.createdAt)}</td>
                  <td>{entry.createdBy}</td>
                </tr>
              {/each}
            </tbody>
          </Table>
        {/if}
      </Card>

      <Card>
        <div class="section-header">
          <h2 class="section-title">{t('Pricing Tiers')}</h2>
          <Button needs="product:write" variant="secondary" size="sm" on:click={openAddTierModal}>
            {t('Add Tier')}
          </Button>
        </div>
        {#if pricingTiers.length === 0}
          <p class="empty-text">{t('No pricing tiers configured')}</p>
        {:else}
          <div class="tiers-list">
            {#each pricingTiers as tier}
              <div class="tier-item">
                <div class="tier-info">
                  <span class="tier-name">{tier.name}</span>
                  <span class="tier-details">
                    {t('Min Qty: {0} • {1} • {2}% off', tier.minQuantity, formatCurrency(tier.price), Number(tier.discount.toFixed(1)))}
                  </span>
                </div>
                <div class="tier-actions">
                  <Button needs="product:write" variant="ghost" size="sm" on:click={() => openEditTierModal(tier)}>
                    {t('Edit')}
                  </Button>
                  <Button needs="product:write" variant="ghost" size="sm" on:click={() => openDeleteTierModal(tier)}>
                    {t('Delete')}
                  </Button>
                </div>
              </div>
            {/each}
          </div>
        {/if}
      </Card>
    </div>
  {:else}
    <Alert variant="error">{t('Product not found')}</Alert>
  {/if}
</div>

<!-- Update Price Modal -->
<Modal
  bind:open={showUpdatePriceModal}
  title={t('Update Price')}
  size="md"
>
  <div class="modal-form">
    <div class="form-row two-col">
      <Input
        id="newPrice"
        label={t('New Price')}
        type="number"
        placeholder="0.00"
        bind:value={newPrice}
        min="0"
        step="0.01"
        required
      />
      {#if $can('product:cost')}<Input
        id="newCost"
        label={t('New Cost')}
        type="number"
        placeholder="0.00"
        bind:value={newCost}
        min="0"
        step="0.01"
      />{/if}
    </div>
    <div class="form-row">
      <Select
        id="priceType"
        label={t('Price Type')}
        options={[
          { value: 'base', label: t('Base Price') },
          { value: 'sale', label: t('Sale Price') }
        ]}
        bind:value={priceType}
      />
    </div>
    {#if priceType === 'sale'}
      <div class="form-row two-col">
        <Input
          id="saleStart"
          label={t('Sale Start Date')}
          type="date"
          bind:value={saleStartDate}
        />
        <Input
          id="saleEnd"
          label={t('Sale End Date')}
          type="date"
          bind:value={saleEndDate}
        />
      </div>
    {/if}
  </div>
  
  <svelte:fragment slot="footer" let:close>
    <Button variant="secondary" on:click={close} disabled={saving}>
      {t('Cancel')}
    </Button>
    <Button variant="primary" on:click={handleUpdatePrice} loading={saving}>
      {saving ? t('Saving...') : t('Update Price')}
    </Button>
  </svelte:fragment>
</Modal>

<!-- Add Tier Modal -->
<Modal
  bind:open={showAddTierModal}
  title={t('Add Pricing Tier')}
  size="md"
>
  <div class="modal-form">
    <div class="form-row">
      <Input
        id="tierName"
        label={t('Tier Name')}
        type="text"
        placeholder={t('e.g., Wholesale, Bulk')}
        bind:value={tierName}
        required
      />
    </div>
    <div class="form-row two-col">
      <Input
        id="tierMinQty"
        label={t('Minimum Quantity')}
        type="number"
        placeholder="10"
        bind:value={tierMinQty}
        min="1"
        step="1"
        required
      />
      <Input
        id="tierPrice"
        label={t('Tier Price')}
        type="number"
        placeholder="0.00"
        bind:value={tierPrice}
        min="0"
        step="0.01"
        required
      />
    </div>
  </div>
  
  <svelte:fragment slot="footer" let:close>
    <Button variant="secondary" on:click={close} disabled={saving}>
      {t('Cancel')}
    </Button>
    <Button variant="primary" on:click={handleAddTier} loading={saving}>
      {saving ? t('Adding...') : t('Add Tier')}
    </Button>
  </svelte:fragment>
</Modal>

<!-- Edit Tier Modal -->
<Modal
  bind:open={showEditTierModal}
  title={t('Edit Pricing Tier')}
  size="md"
>
  <div class="modal-form">
    <div class="form-row">
      <Input
        id="editTierName"
        label={t('Tier Name')}
        type="text"
        bind:value={tierName}
        required
      />
    </div>
    <div class="form-row two-col">
      <Input
        id="editTierMinQty"
        label={t('Minimum Quantity')}
        type="number"
        bind:value={tierMinQty}
        min="1"
        step="1"
        required
      />
      <Input
        id="editTierPrice"
        label={t('Tier Price')}
        type="number"
        bind:value={tierPrice}
        min="0"
        step="0.01"
        required
      />
    </div>
  </div>
  
  <svelte:fragment slot="footer" let:close>
    <Button variant="secondary" on:click={close} disabled={saving}>
      {t('Cancel')}
    </Button>
    <Button variant="primary" on:click={handleUpdateTier} loading={saving}>
      {saving ? t('Saving...') : t('Save Changes')}
    </Button>
  </svelte:fragment>
</Modal>

<!-- Delete Tier Modal -->
<Modal
  bind:open={showDeleteTierModal}
  title={t('Delete Pricing Tier')}
  size="sm"
>
  <p>{t('Are you sure you want to delete the pricing tier')} <strong>{selectedTier?.name}</strong>{t('? This action cannot be undone.')}</p>
  
  <svelte:fragment slot="footer" let:close>
    <Button variant="secondary" on:click={() => { close(); showDeleteTierModal = false; }} disabled={saving}>
      {t('Cancel')}
    </Button>
    <Button variant="danger" on:click={handleDeleteTier} loading={saving}>
      {saving ? t('Deleting...') : t('Delete')}
    </Button>
  </svelte:fragment>
</Modal>

<style>
  .page-container {
    padding: 1.5rem;
    max-width: 1200px;
    margin: 0 auto;
  }

  .loading-container,
  .error-container {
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
    flex: 1;
  }

  .header-nav {
    margin-bottom: 0.5rem;
  }

  .page-title {
    font-size: 1.875rem;
    font-weight: 700;
    color: var(--color-gray-900);
    margin: 0;
  }

  .page-description {
    color: var(--color-gray-500);
    margin-top: 0.25rem;
  }

  .header-actions {
    display: flex;
    gap: 0.5rem;
  }

  .stats-grid {
    display: grid;
    grid-template-columns: repeat(4, 1fr);
    gap: 1rem;
    margin-bottom: 1.5rem;
  }

  :global(.stat-card) {
    display: flex;
    align-items: center;
    gap: 1rem;
    padding: 1.25rem;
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

  .stat-icon.purple {
    background-color: var(--color-purple-100);
    color: var(--color-purple-600);
  }

  .stat-icon.yellow {
    background-color: var(--color-yellow-100);
    color: var(--color-yellow-600);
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

  .content-grid {
    display: grid;
    grid-template-columns: 2fr 1fr;
    gap: 1rem;
  }

  .section-header {
    display: flex;
    justify-content: space-between;
    align-items: center;
    margin-bottom: 1rem;
  }

  .section-title {
    font-size: 1.125rem;
    font-weight: 600;
    color: var(--color-gray-900);
    margin: 0;
  }

  .empty-text {
    color: var(--color-gray-500);
    text-align: center;
    padding: 2rem;
  }

  .tiers-list {
    display: flex;
    flex-direction: column;
    gap: 0.75rem;
  }

  .tier-item {
    display: flex;
    justify-content: space-between;
    align-items: center;
    padding: 0.75rem;
    border: 1px solid var(--color-gray-200);
    border-radius: 0.5rem;
  }

  .tier-info {
    display: flex;
    flex-direction: column;
    gap: 0.25rem;
  }

  .tier-name {
    font-weight: 600;
    color: var(--color-gray-900);
  }

  .tier-details {
    font-size: 0.875rem;
    color: var(--color-gray-500);
  }

  .tier-actions {
    display: flex;
    gap: 0.25rem;
  }

  .modal-form {
    display: flex;
    flex-direction: column;
    gap: 1rem;
  }

  .form-row {
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
  }

  .form-row.two-col {
    display: grid;
    grid-template-columns: repeat(2, 1fr);
    gap: 1rem;
  }

  @media (max-width: 768px) {
    .stats-grid {
      grid-template-columns: repeat(2, 1fr);
    }

    .content-grid {
      grid-template-columns: 1fr;
    }

    .page-header {
      flex-direction: column;
      gap: 1rem;
    }

    .form-row.two-col {
      grid-template-columns: 1fr;
    }
  }

  @media (max-width: 480px) {
    .stats-grid {
      grid-template-columns: 1fr;
    }
  }
</style>
