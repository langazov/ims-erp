<script lang="ts">
  import { t } from '$lib/i18n';
  import { onMount } from 'svelte';
  import { goto, page } from '$lib/router';
  import Alert from '$lib/shared/components/display/Alert.svelte';
  import Spinner from '$lib/shared/components/display/Spinner.svelte';
  import { errorMessage } from '$lib/shared/api';
  import { getWarehouseById, type Warehouse } from '$lib/shared/api/warehouse';
  import { toast } from '$lib/shared/stores/toast';
  import WarehouseForm from '$lib/plugins/warehouse/components/WarehouseForm.svelte';

  const warehouseId = $page.params.id;

  let warehouse: Warehouse | null = null;
  let error = '';

  onMount(async () => {
    try {
      warehouse = await getWarehouseById(warehouseId);
    } catch (err) {
      error = errorMessage(err, t('Failed to load warehouse'));
    }
  });

  const back = () => goto(`/warehouse/${warehouseId}`);
</script>

<svelte:head>
  <title>{t('Edit Warehouse')} | ERP System</title>
</svelte:head>

<div class="page-container">
  <div class="page-header">
    <h1 class="page-title">{t('Edit Warehouse')}</h1>
    {#if warehouse}
      <p class="page-description">{warehouse.name}</p>
    {/if}
  </div>

  {#if error}
    <Alert variant="error">{error}</Alert>
  {:else if warehouse}
    <WarehouseForm
      {warehouse}
      on:saved={() => {
        toast.success('Warehouse saved');
        back();
      }}
      on:cancel={back}
    />
  {:else}
    <Spinner size="lg" />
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
</style>
