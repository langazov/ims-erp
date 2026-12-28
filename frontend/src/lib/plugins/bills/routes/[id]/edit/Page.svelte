<script lang="ts">
  import { t } from '$lib/i18n';
  import { onMount } from 'svelte';
  import { goto, page } from '$lib/router';
  import Alert from '$lib/shared/components/display/Alert.svelte';
  import { errorMessage } from '$lib/shared/api';
  import { getBill, type Bill } from '$lib/shared/api/bills';
  import { toast } from '$lib/shared/stores/toast';
  import BillEditor from '../../../components/BillEditor.svelte';

  const id = $page.params.id;
  let bill = $state<Bill | null>(null);
  let error = $state('');

  onMount(async () => {
    try {
      bill = await getBill(id);
    } catch (err) {
      error = errorMessage(err, t('The bill could not be loaded'));
    }
  });
</script>

<svelte:head><title>{t('Edit Bill')} | ERP System</title></svelte:head>

<div class="page-container narrow flex flex-col gap-5">
  <h1 class="page-title">{t('Edit Bill {0}', bill?.number ?? '')}</h1>
  {#if error}<Alert variant="error">{error}</Alert>{/if}
  {#if bill}
    <BillEditor {bill} onsaved={() => { toast.success(t('Bill saved')); goto(`/bills/${id}`); }} oncancel={() => goto(`/bills/${id}`)} />
  {/if}
</div>
