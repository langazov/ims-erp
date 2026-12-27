<script lang="ts">
  import { can } from '$lib/shared/stores/permissions';
  import { locale, t, value } from '$lib/i18n';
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
  import { createVariant, deleteProduct, getProductById, getVariants, updateProduct, type Product, type ProductStatus } from '$lib/shared/api/products';

  const productId = $page.params.id;

  let product: Product | null = null;
  let variants: Product[] = [];
  let loading = true;
  let error: string | null = null;
  let showCreateModal = false;
  let showEditModal = false;
  let showDeleteModal = false;
  let saving = false;
  let selectedVariant: Product | null = null;

  // Form fields
  let variantSku = '';
  let variantName = '';
  let variantPrice = '';
  let variantCost = '';
  let variantStock = '';
  let variantStatus: ProductStatus = 'active';
  let variantAttributes: { key: string; value: string }[] = [{ key: '', value: '' }];

  const columns = [
    { key: 'sku', label: 'SKU', sortable: true },
    { key: 'name', label: t('Name'), sortable: true },
    { key: 'attributes', label: t('Attributes'), sortable: false },
    { key: 'price', label: t('Price'), sortable: true },
    { key: 'stock', label: t('Stock'), sortable: true },
    { key: 'status', label: t('Status'), sortable: true },
    { key: 'actions', label: t('Actions'), sortable: false }
  ];

  async function loadData() {
    error = null;
    try {
      [product, variants] = await Promise.all([getProductById(productId), getVariants(productId)]);
    } catch (err) {
      error = errorMessage(err, t('Failed to load product variants'));
    } finally {
      loading = false;
    }
  }

  /** Runs a change, then shows the variants as the server has them. Returns false if it failed. */
  async function change(action: () => Promise<unknown>, done: string, failed: string): Promise<boolean> {
    saving = true;
    try {
      await action();
      variants = await getVariants(productId);
      toast.success(done);
      return true;
    } catch (err) {
      toast.error(errorMessage(err, failed));
      return false;
    } finally {
      saving = false;
    }
  }

  function formValues() {
    return {
      sku: variantSku.trim(),
      name: variantName.trim(),
      price: Number(variantPrice) || 0,
      cost: $can('product:cost') ? Number(variantCost) || 0 : undefined,
      stockQuantity: parseInt(variantStock, 10) || 0,
      attributes: Object.fromEntries(variantAttributes.filter((a) => a.key.trim() && a.value.trim()).map((a) => [a.key.trim(), a.value.trim()]))
    };
  }

  function formatCurrency(value: number): string {
    return new Intl.NumberFormat(locale, {
      style: 'currency',
      currency: 'USD'
    }).format(value);
  }

  function getStatusVariant(status: string): 'green' | 'gray' {
    return status === 'active' ? 'green' : 'gray';
  }

  function formatAttributes(attrs: Record<string, string>): string {
    return Object.entries(attrs)
      .map(([key, value]) => `${key}: ${value}`)
      .join(', ');
  }

  function handleBack() {
    goto(`/products/${productId}`);
  }

  function openCreateModal() {
    variantSku = '';
    variantName = '';
    variantPrice = String(product?.price ?? '');
    variantCost = String(product?.cost ?? '');
    variantStock = '';
    variantStatus = 'active';
    variantAttributes = [{ key: '', value: '' }];
    showCreateModal = true;
  }

  function openEditModal(variant: Product) {
    selectedVariant = variant;
    variantSku = variant.sku;
    variantName = variant.name;
    variantPrice = String(variant.price);
    variantCost = String(variant.cost ?? '');
    variantStock = variant.stockQuantity.toString();
    variantStatus = variant.status;
    variantAttributes = Object.entries(variant.attributes).map(([key, value]) => ({ key, value: String(value) }));
    if (variantAttributes.length === 0) variantAttributes = [{ key: '', value: '' }];
    showEditModal = true;
  }

  function openDeleteModal(variant: Product) {
    selectedVariant = variant;
    showDeleteModal = true;
  }

  function addAttribute() {
    variantAttributes = [...variantAttributes, { key: '', value: '' }];
  }

  function removeAttribute(index: number) {
    variantAttributes = variantAttributes.filter((_, i) => i !== index);
  }

  async function handleCreateVariant() {
    const create = () => createVariant(productId, { ...formValues(), status: variantStatus });
    if (await change(create, t('Variant created'), t('Failed to create variant'))) showCreateModal = false;
  }

  async function handleUpdateVariant() {
    const { id, stockQuantity: oldStock } = selectedVariant!;
    const { stockQuantity, ...values } = formValues();
    // The stock is only sent when it was changed here, so that a sale in the meantime is not undone
    const update = () => updateProduct(id, { ...values, status: variantStatus, ...(stockQuantity !== oldStock ? { stockQuantity } : {}) });
    if (await change(update, t('Variant saved'), t('Failed to update variant'))) showEditModal = false;
  }

  async function handleDeleteVariant() {
    if (await change(() => deleteProduct(selectedVariant!.id), t('Variant deleted'), t('Failed to delete variant'))) showDeleteModal = false;
  }

  onMount(() => {
    loadData();
  });
</script>

<svelte:head>
  <title>{product ? `${product.name} - ${t('Variants')}` : t('Product Variants')} | ERP System</title>
</svelte:head>

<div class="page-container">
  {#if loading}
    <div class="loading-container">
      <Spinner size="lg" />
      <p>{t('Loading variants...')}</p>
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
        <p class="page-description">{t('Manage product variants and options')}</p>
      </div>
      <div class="header-actions">
        <Button needs="product:write" variant="primary" on:click={openCreateModal}>
          {t('Add Variant')}
        </Button>
      </div>
    </div>

    {#if variants.length === 0}
      <Card>
        <div class="empty-container">
          <svg class="w-16 h-16 text-gray-300 mb-4" fill="none" stroke="currentColor" viewBox="0 0 24 24">
            <path stroke-linecap="round" stroke-linejoin="round" stroke-width="1.5" d="M4 6h16M4 10h16M4 14h16M4 18h16" />
          </svg>
          <p class="text-gray-500 mb-4">{t('No variants found for this product')}</p>
          <Button needs="product:write" variant="primary" on:click={openCreateModal}>
            {t('Create First Variant')}
          </Button>
        </div>
      </Card>
    {:else}
      <Card>
        <Table {columns}>
          <tbody>
            {#each variants as variant}
              <tr>
                <td class="font-medium">{variant.sku}</td>
                <td>{variant.name}</td>
                <td>
                  <span class="text-sm text-gray-600">
                    {formatAttributes(variant.attributes)}
                  </span>
                </td>
                <td>{formatCurrency(variant.price)}</td>
                <td>
                  <span class={variant.stockQuantity <= variant.lowStockThreshold ? 'text-red-600 font-medium' : ''}>
                    {variant.stockQuantity}
                  </span>
                </td>
                <td>
                  <Badge variant={getStatusVariant(variant.status)}>
                    {value(variant.status)}
                  </Badge>
                </td>
                <td>
                  <div class="actions-cell">
                    <Button needs="product:write" variant="ghost" size="sm" on:click={() => openEditModal(variant)}>
                      {t('Edit')}
                    </Button>
                    <Button needs="product:delete" variant="ghost" size="sm" on:click={() => openDeleteModal(variant)}>
                      {t('Delete')}
                    </Button>
                  </div>
                </td>
              </tr>
            {/each}
          </tbody>
        </Table>
      </Card>
    {/if}
  {:else}
    <Alert variant="error">{t('Product not found')}</Alert>
  {/if}
</div>

<!-- Create Variant Modal -->
<Modal
  bind:open={showCreateModal}
  title={t('Create Variant')}
  size="lg"
>
  <div class="modal-form">
    <div class="form-row">
      <Input
        id="variantSku"
        label={t('SKU')}
        type="text"
        placeholder={t('Enter variant SKU')}
        bind:value={variantSku}
        required
      />
    </div>
    <div class="form-row">
      <Input
        id="variantName"
        label={t('Variant Name')}
        type="text"
        placeholder={t('e.g., Red, Large')}
        bind:value={variantName}
        required
      />
    </div>
    <div class="form-row two-col">
      <Input
        id="variantPrice"
        label={t('Price')}
        type="number"
        placeholder="0.00"
        bind:value={variantPrice}
        min="0"
        step="0.01"
      />
      {#if $can('product:cost')}<Input
        id="variantCost"
        label={t('Cost')}
        type="number"
        placeholder="0.00"
        bind:value={variantCost}
        min="0"
        step="0.01"
      />{/if}
    </div>
    <div class="form-row two-col">
      <Input
        id="variantStock"
        label={t('Stock Quantity')}
        type="number"
        placeholder="0"
        bind:value={variantStock}
        min="0"
        step="1"
      />
      <Select
        id="variantStatus"
        label={t('Status')}
        options={[
          { value: 'active', label: t('Active') },
          { value: 'inactive', label: t('Inactive') }
        ]}
        bind:value={variantStatus}
      />
    </div>
    <div class="form-row">
      <label class="attributes-label">{t('Attributes')}</label>
      {#each variantAttributes as attr, index}
        <div class="attribute-row">
          <Input
            id="attr-key-{index}"
            type="text"
            placeholder={t('e.g., Color')}
            bind:value={attr.key}
          />
          <Input
            id="attr-value-{index}"
            type="text"
            placeholder={t('e.g., Red')}
            bind:value={attr.value}
          />
          <Button 
            variant="ghost" 
            size="sm" 
            on:click={() => removeAttribute(index)}
            disabled={variantAttributes.length === 1}
          >
            {t('Remove')}
          </Button>
        </div>
      {/each}
      <Button variant="secondary" size="sm" on:click={addAttribute} class="mt-2">
        {t('+ Add Attribute')}
      </Button>
    </div>
  </div>
  
  <svelte:fragment slot="footer" let:close>
    <Button variant="secondary" on:click={close} disabled={saving}>
      {t('Cancel')}
    </Button>
    <Button variant="primary" on:click={handleCreateVariant} loading={saving}>
      {saving ? t('Creating...') : t('Create Variant')}
    </Button>
  </svelte:fragment>
</Modal>

<!-- Edit Variant Modal -->
<Modal
  bind:open={showEditModal}
  title={t('Edit Variant')}
  size="lg"
>
  <div class="modal-form">
    <div class="form-row">
      <Input
        id="editVariantSku"
        label={t('SKU')}
        type="text"
        bind:value={variantSku}
        required
      />
    </div>
    <div class="form-row">
      <Input
        id="editVariantName"
        label={t('Variant Name')}
        type="text"
        bind:value={variantName}
        required
      />
    </div>
    <div class="form-row two-col">
      <Input
        id="editVariantPrice"
        label={t('Price')}
        type="number"
        bind:value={variantPrice}
        min="0"
        step="0.01"
      />
      {#if $can('product:cost')}<Input
        id="editVariantCost"
        label={t('Cost')}
        type="number"
        bind:value={variantCost}
        min="0"
        step="0.01"
      />{/if}
    </div>
    <div class="form-row two-col">
      <Input
        id="editVariantStock"
        label={t('Stock Quantity')}
        type="number"
        bind:value={variantStock}
        min="0"
        step="1"
      />
      <Select
        id="editVariantStatus"
        label={t('Status')}
        options={[
          { value: 'active', label: t('Active') },
          { value: 'inactive', label: t('Inactive') }
        ]}
        bind:value={variantStatus}
      />
    </div>
    <div class="form-row">
      <label class="attributes-label">{t('Attributes')}</label>
      {#each variantAttributes as attr, index}
        <div class="attribute-row">
          <Input
            id="edit-attr-key-{index}"
            type="text"
            placeholder={t('e.g., Color')}
            bind:value={attr.key}
          />
          <Input
            id="edit-attr-value-{index}"
            type="text"
            placeholder={t('e.g., Red')}
            bind:value={attr.value}
          />
          <Button 
            variant="ghost" 
            size="sm" 
            on:click={() => removeAttribute(index)}
            disabled={variantAttributes.length === 1}
          >
            {t('Remove')}
          </Button>
        </div>
      {/each}
      <Button variant="secondary" size="sm" on:click={addAttribute} class="mt-2">
        {t('+ Add Attribute')}
      </Button>
    </div>
  </div>
  
  <svelte:fragment slot="footer" let:close>
    <Button variant="secondary" on:click={close} disabled={saving}>
      {t('Cancel')}
    </Button>
    <Button variant="primary" on:click={handleUpdateVariant} loading={saving}>
      {saving ? t('Saving...') : t('Save Changes')}
    </Button>
  </svelte:fragment>
</Modal>

<!-- Delete Variant Modal -->
<Modal
  bind:open={showDeleteModal}
  title={t('Delete Variant')}
  size="sm"
>
  <p>{t('Are you sure you want to delete the variant')} <strong>{selectedVariant?.name}</strong>{t('? This action cannot be undone.')}</p>
  
  <svelte:fragment slot="footer" let:close>
    <Button variant="secondary" on:click={() => { close(); showDeleteModal = false; }} disabled={saving}>
      {t('Cancel')}
    </Button>
    <Button variant="danger" on:click={handleDeleteVariant} loading={saving}>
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

  .empty-container {
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    padding: 3rem;
    color: var(--color-gray-500);
  }

  .actions-cell {
    display: flex;
    gap: 0.5rem;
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

  .attributes-label {
    font-size: 0.875rem;
    font-weight: 500;
    color: var(--color-gray-700);
  }

  .attribute-row {
    display: grid;
    grid-template-columns: 1fr 1fr auto;
    gap: 0.5rem;
    align-items: flex-start;
  }

  @media (max-width: 640px) {
    .page-header {
      flex-direction: column;
      gap: 1rem;
    }

    .form-row.two-col {
      grid-template-columns: 1fr;
    }

    .attribute-row {
      grid-template-columns: 1fr;
    }
  }
</style>
