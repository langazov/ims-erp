<script lang="ts">
  import { t } from '$lib/i18n';
  import { goto, page } from '$lib/router';
  import { toast } from '$lib/shared/stores/toast';
  import BillEditor from '../../components/BillEditor.svelte';

  const supplierId = $page.url.searchParams.get('supplier') ?? '';
  const projectId = $page.url.searchParams.get('projectId') ?? '';
</script>

<svelte:head><title>{t('New Bill')} | ERP System</title></svelte:head>

<div class="mx-auto flex max-w-4xl flex-col gap-6 p-6">
  <h1 class="text-2xl font-bold text-gray-900 dark:text-white">{t('New Bill')}</h1>
  <BillEditor {supplierId} {projectId} onsaved={(saved) => { toast.success(t('Bill saved')); goto(`/bills/${saved.id}`); }} oncancel={() => goto('/bills')} />
</div>
