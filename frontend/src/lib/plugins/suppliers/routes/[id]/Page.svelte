<script lang="ts">
  import Link from '$lib/shared/components/display/Link.svelte';
  import { t } from '$lib/i18n';
  import { onMount } from 'svelte';
  import { goto, page } from '$lib/router';
  import Alert from '$lib/shared/components/display/Alert.svelte';
  import Badge from '$lib/shared/components/display/Badge.svelte';
  import Button from '$lib/shared/components/forms/Button.svelte';
  import Card from '$lib/shared/components/layout/Card.svelte';
  import ConfirmModal from '$lib/shared/components/layout/ConfirmModal.svelte';
  import { errorMessage } from '$lib/shared/api';
  import { deleteSupplier, getBills, getSupplier, type Bill, type Supplier } from '$lib/shared/api/bills';
  import { toast } from '$lib/shared/stores/toast';
  import { badge, canDelete, canEdit, day, money } from '$lib/plugins/bills/display';
  import SupplierForm from '../../components/SupplierForm.svelte';

  const id = $page.params.id;
  let supplier = $state<Supplier | null>(null);
  let bills: Bill[] = $state([]);
  let error = $state('');
  let confirming = $state(false);

  onMount(async () => {
    try {
      const [loaded, recent] = await Promise.all([getSupplier(id), getBills({ supplierId: id, pageSize: 10, sortBy: 'issueDate' })]);
      [supplier, bills] = [loaded, recent.data];
    } catch (err) {
      error = errorMessage(err, t('The supplier could not be loaded'));
    }
  });

  async function remove() {
    confirming = false;
    try {
      await deleteSupplier(id);
      toast.success(t('Supplier deleted'));
      goto('/suppliers');
    } catch (err) {
      error = errorMessage(err, t('The supplier could not be deleted'));
    }
  }
</script>

<svelte:head><title>{supplier?.name ?? t('Supplier')} | ERP System</title></svelte:head>

<div class="mx-auto flex max-w-3xl flex-col gap-6 p-6">
  {#if error}<Alert variant="error">{error}</Alert>{/if}
  {#if supplier}
    <div class="flex flex-wrap items-center justify-between gap-3">
      <h1 class="text-2xl font-bold text-gray-900 dark:text-white">{supplier.name}</h1>
      <div class="flex gap-2">
        {#if $canEdit}<Button needs="purchase:write" variant="secondary" on:click={() => goto(`/bills/new?supplier=${id}`)}>{t('New Bill')}</Button>{/if}
        {#if $canDelete && !bills.length}<Button variant="danger" on:click={() => (confirming = true)}>{t('Delete')}</Button>{/if}
      </div>
    </div>
    <Card>
      <SupplierForm {supplier} onsaved={(saved) => { supplier = saved; toast.success(t('Supplier saved')); }} />
    </Card>
    <Card>
      <h2 class="mb-3 text-lg font-semibold text-gray-900 dark:text-white">{t('Latest bills')}</h2>
      {#each bills as bill (bill.id)}
        <Link class="flex items-center justify-between gap-4 border-b border-gray-100 py-2 text-sm text-gray-700 last:border-0 hover:text-primary-600 dark:border-gray-700 dark:text-gray-300" href="/bills/{bill.id}">
          <span>{bill.number} · {day(bill.issueDate)}</span>
          <span class="flex items-center gap-3">{money(bill.type === 'credit_note' ? -bill.total : bill.total, bill.currency)} <Badge variant={badge(bill).variant}>{badge(bill).label}</Badge></span>
        </Link>
      {:else}
        <p class="text-sm text-gray-500">{t('No bills yet')}</p>
      {/each}
    </Card>
  {/if}
</div>

<ConfirmModal bind:open={confirming} title={t('Delete Supplier')} message={t('Delete {0}?', supplier?.name)} confirmLabel={t('Delete')} on:confirm={remove} on:cancel={() => (confirming = false)} />
