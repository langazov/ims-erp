<script lang="ts">
  import { t } from '$lib/i18n';
  import { quantityHint, quantityProblem, typeOptions } from '$lib/plugins/warehouse/operations';
  import { warehouseOptions, type Option } from '$lib/shared/utils/options';
  import { loadAll } from '$lib/shared/utils/files';
  import { createOperation, getLocations, getWarehouseById, type OperationType, type Warehouse } from '$lib/shared/api/warehouse';
  import { getProducts } from '$lib/shared/api/products';
  import { toast } from '$lib/shared/stores/toast';
  import { errorMessage } from '$lib/shared/api';
  import { onMount } from 'svelte';
  import { page } from '$lib/router';
  import { goto } from '$lib/router';
  import Button from '$lib/shared/components/forms/Button.svelte';
  import Card from '$lib/shared/components/layout/Card.svelte';
  import Input from '$lib/shared/components/forms/Input.svelte';
  import Select from '$lib/shared/components/forms/Select.svelte';
  import Spinner from '$lib/shared/components/display/Spinner.svelte';
  import Alert from '$lib/shared/components/display/Alert.svelte';
  import Form from '$lib/shared/components/forms/Form.svelte';
  import { ArrowLeft, Plus, Trash2 } from 'lucide-svelte';

  const warehouseId = $page.params.id;

  interface ItemDraft {
    id: string;
    productId: string;
    quantity: string | number;
    locationId: string;
  }

  let warehouse: Warehouse | null = null;
  let productOptions: Option[] = [];
  let locationOptions: Option[] = [];
  let warehouses: Option[] = [];
  let loading = true;
  let saving = false;
  let error: string | null = null;

  let operationType: OperationType = 'receipt';
  let toWarehouseId = '';
  let notes = '';
  let items: ItemDraft[] = [];

  async function loadWarehouse() {
    loading = true;
    try {
      const [loaded, locations, products, others] = await Promise.all([
        getWarehouseById(warehouseId),
        getLocations(warehouseId),
        loadAll((page, pageSize) => getProducts({ page, pageSize, includeVariants: true, sortBy: 'name', sortOrder: 'asc' })),
        warehouseOptions()
      ]);
      warehouse = loaded;
      locationOptions = [
        { value: '', label: t('No location') },
        ...locations.filter((l) => l.isActive).map((l) => ({ value: l.id, label: l.name === l.code ? l.code : `${l.code} - ${l.name}` }))
      ];
      productOptions = products.map((p) => ({ value: p.id, label: `${p.sku} · ${p.name}` }));
      warehouses = others.filter((o) => o.value !== warehouseId);
    } catch (err) {
      error = errorMessage(err, t('Failed to load warehouse'));
    } finally {
      loading = false;
    }
  }

  function addItem() {
    items = [...items, { id: crypto.randomUUID(), productId: '', quantity: '1', locationId: '' }];
  }

  function removeItem(itemId: string) {
    items = items.filter(item => item.id !== itemId);
  }


  async function handleSubmit() {
    error = check();
    if (error) return;
    saving = true;
    try {
      const operation = await createOperation(warehouseId, {
        type: operationType,
        toWarehouseId: operationType === 'transfer' ? toWarehouseId : undefined,
        notes: notes.trim(),
        items: items.map((item) => ({ productId: item.productId, locationId: item.locationId || undefined, expectedQty: Number(item.quantity) }))
      });
      toast.success(t('Operation created'));
      goto(`/warehouse/${warehouseId}/operations/${operation.id}`);
    } catch (err) {
      error = errorMessage(err, t('Failed to create operation'));
    } finally {
      saving = false;
    }
  }

  function check(): string | null {
    if (items.length === 0) return t('Please add at least one item');
    if (operationType === 'transfer' && !toWarehouseId) return t('Choose the warehouse to transfer to');
    for (const [i, item] of items.entries()) {
      if (!item.productId) return t('Item {0}: choose a product', i + 1);
      const problem = String(item.quantity).trim() === '' ? t('Enter a quantity') : quantityProblem(operationType, Number(item.quantity));
      if (problem) return t('Item {0}: {1}', i + 1, problem);
    }
    return null;
  }

  function handleCancel() {
    goto(`/warehouse/${warehouseId}/operations`);
  }

  onMount(() => {
    loadWarehouse();
    addItem();
  });
</script>

<svelte:head>
  <title>{t('New Operation')} | ERP System</title>
</svelte:head>

<div class="page-container">
  <div class="page-header">
    <div class="header-content">
      <Button variant="ghost" on:click={handleCancel} class="back-button">
        <ArrowLeft class="w-4 h-4 mr-2" />
        {t('Back to Operations')}
      </Button>
      <h1 class="page-title">{t('Create New Operation')}</h1>
      <p class="page-description">
        {warehouse ? `${warehouse.name} (${warehouse.code})` : t('Loading warehouse...')}
      </p>
    </div>
  </div>

  {#if error}
    <Alert variant="error" dismissible on:dismiss={() => error = null} class="mb-4">
      {error}
    </Alert>
  {/if}

  {#if loading}
    <div class="loading-container">
      <Spinner size="lg" />
      <p>{t('Loading...')}</p>
    </div>
  {:else}
    <Form on:submit={handleSubmit} class="space-y-6">
      <!-- Operation Details -->
      <Card>
        <h2 class="section-title">{t('Operation Details')}</h2>
        <div class="form-grid">
          <Select
            label={t('Operation Type')}
            bind:value={operationType}
            options={typeOptions}
            helpText={quantityHint(operationType)}
            required
          />
          {#if operationType === 'transfer'}
            <Select id="toWarehouse" label={t('To Warehouse')} bind:value={toWarehouseId} options={warehouses} required />
          {/if}
        </div>
        <div class="mt-4">
          <Input
            label={t('Notes')}
            bind:value={notes}
            placeholder={t('For example the purchase order number')}
          />
        </div>
      </Card>

      <!-- Items -->
      <Card>
        <div class="items-header">
          <h2 class="section-title">{t('Items')}</h2>
          <Button type="button" variant="secondary" size="sm" on:click={addItem}>
            <Plus class="w-4 h-4 mr-2" />
            {t('Add Item')}
          </Button>
        </div>

        {#if items.length === 0}
          <div class="empty-state">
            <p>{t('No items added. Click "Add Item" to start.')}</p>
          </div>
        {:else}
          <div class="items-list">
            {#each items as item, index (item.id)}
              <div class="item-row">
                <div class="item-number">{index + 1}</div>
                <div class="item-fields">
                  <Select id="product-{item.id}" label={t('Product')} bind:value={item.productId} options={productOptions} placeholder={t('Select a product')} required />
                  <Input
                    label={t('Quantity')}
                    type="number"
                    bind:value={item.quantity}
                    step="1"
                    required
                  />
                  <Select
                    label={t('Location')}
                    bind:value={item.locationId}
                    options={locationOptions}
                  />
                </div>
                <Button
                  type="button"
                  variant="ghost"
                  size="sm"
                  class="delete-button"
                  on:click={() => removeItem(item.id)}
                >
                  <Trash2 class="w-4 h-4 text-red-500" />
                </Button>
              </div>
            {/each}
          </div>
        {/if}
      </Card>

      <!-- Actions -->
      <div class="actions">
        <Button type="button" variant="secondary" on:click={handleCancel}>
          {t('Cancel')}
        </Button>
        <Button type="submit" variant="primary" loading={saving}>
          {saving ? t('Creating...') : t('Create Operation')}
        </Button>
      </div>
    </Form>
  {/if}
</div>

<style>
  .page-container {
    padding: 1.5rem;
    max-width: 900px;
    margin: 0 auto;
  }

  .page-header {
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

  .loading-container {
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    padding: 3rem;
    gap: 1rem;
    color: var(--color-gray-500);
  }

  .section-title {
    font-size: 1.125rem;
    font-weight: 600;
    color: var(--color-gray-900);
    margin-bottom: 1rem;
  }

  .form-grid {
    display: grid;
    grid-template-columns: repeat(3, 1fr);
    gap: 1rem;
  }

  .items-header {
    display: flex;
    justify-content: space-between;
    align-items: center;
    margin-bottom: 1rem;
  }

  .items-header .section-title {
    margin-bottom: 0;
  }

  .empty-state {
    text-align: center;
    padding: 2rem;
    color: var(--color-gray-500);
  }

  .items-list {
    display: flex;
    flex-direction: column;
    gap: 1rem;
  }

  .item-row {
    display: flex;
    align-items: flex-end;
    gap: 1rem;
    padding: 1rem;
    background-color: var(--color-gray-50);
    border-radius: 0.5rem;
  }

  .item-number {
    width: 2rem;
    height: 2rem;
    display: flex;
    align-items: center;
    justify-content: center;
    background-color: var(--color-primary-100);
    color: var(--color-primary-700);
    font-weight: 600;
    border-radius: 0.375rem;
    flex-shrink: 0;
  }

  .item-fields {
    flex: 1;
    display: grid;
    grid-template-columns: 2fr 1fr 2fr;
    gap: 1rem;
  }

  .delete-button {
    flex-shrink: 0;
  }

  .actions {
    display: flex;
    justify-content: flex-end;
    gap: 0.75rem;
  }

  @media (max-width: 768px) {
    .form-grid {
      grid-template-columns: 1fr;
    }

    .item-row {
      flex-direction: column;
      align-items: stretch;
    }

    .item-fields {
      grid-template-columns: 1fr;
    }

    .actions {
      flex-direction: column;
    }
  }
</style>

