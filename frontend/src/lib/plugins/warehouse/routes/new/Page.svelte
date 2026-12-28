<script lang="ts">
  import { t } from '$lib/i18n';
  import { goto } from '$lib/router';
  import { toast } from '$lib/shared/stores/toast';
  import WarehouseForm from '$lib/plugins/warehouse/components/WarehouseForm.svelte';
</script>

<svelte:head>
  <title>{t('New Warehouse')} | ERP System</title>
</svelte:head>

<div class="page-container narrow">
  <div class="page-header">
    <h1 class="page-title">{t('New Warehouse')}</h1>
    <p class="page-description">{t('Create a new warehouse location')}</p>
  </div>

  <WarehouseForm
    on:saved={(e) => {
      toast.success('Warehouse created');
      goto(`/warehouse/${e.detail.id}`);
    }}
    on:cancel={() => goto('/warehouse')}
  />
</div>
