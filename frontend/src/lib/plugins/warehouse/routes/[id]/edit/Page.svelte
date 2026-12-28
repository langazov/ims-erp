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

<div class="page-container narrow">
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
