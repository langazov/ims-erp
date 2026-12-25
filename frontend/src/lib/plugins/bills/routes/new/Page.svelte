<script lang="ts">
  import { goto, page } from '$lib/router';
  import { toast } from '$lib/shared/stores/toast';
  import BillEditor from '../../components/BillEditor.svelte';

  const supplierId = $page.url.searchParams.get('supplier') ?? '';
</script>

<svelte:head><title>New Bill | ERP System</title></svelte:head>

<div class="mx-auto flex max-w-4xl flex-col gap-6 p-6">
  <h1 class="text-2xl font-bold text-gray-900 dark:text-white">New Bill</h1>
  <BillEditor {supplierId} onsaved={(saved) => { toast.success('Bill saved'); goto(`/bills/${saved.id}`); }} oncancel={() => goto('/bills')} />
</div>
