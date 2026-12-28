<script lang="ts">
  import { t } from '$lib/i18n';
  import { goto } from '$lib/router';
  import Card from '$lib/shared/components/layout/Card.svelte';
  import { toast } from '$lib/shared/stores/toast';
  import SupplierForm from '../../components/SupplierForm.svelte';
</script>

<svelte:head><title>{t('New Supplier')} | ERP System</title></svelte:head>

<div class="page-container narrow flex flex-col gap-5">
  <h1 class="page-title">{t('New Supplier')}</h1>
  <Card>
    <SupplierForm onsaved={(saved) => { toast.success(t('Supplier saved')); goto(`/suppliers/${saved.id}`); }} />
  </Card>
</div>
