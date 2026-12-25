<script lang="ts">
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
  import { badge, canApprove, canEdit, day, money } from '$lib/plugins/bills/display';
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
      error = errorMessage(err, 'The supplier could not be loaded');
    }
  });

  async function remove() {
    confirming = false;
    try {
      await deleteSupplier(id);
      toast.success('Supplier deleted');
      goto('/suppliers');
    } catch (err) {
      error = errorMessage(err, 'The supplier could not be deleted');
    }
  }
</script>

<svelte:head><title>{supplier?.name ?? 'Supplier'} | ERP System</title></svelte:head>

<div class="mx-auto flex max-w-3xl flex-col gap-6 p-6">
  {#if error}<Alert variant="error">{error}</Alert>{/if}
  {#if supplier}
    <div class="flex flex-wrap items-center justify-between gap-3">
      <h1 class="text-2xl font-bold text-gray-900 dark:text-white">{supplier.name}</h1>
      <div class="flex gap-2">
        {#if $canEdit}<Button variant="secondary" on:click={() => goto(`/bills/new?supplier=${id}`)}>New Bill</Button>{/if}
        {#if $canApprove && !bills.length}<Button variant="danger" on:click={() => (confirming = true)}>Delete</Button>{/if}
      </div>
    </div>
    <Card>
      <SupplierForm {supplier} onsaved={(saved) => { supplier = saved; toast.success('Supplier saved'); }} />
    </Card>
    <Card>
      <h2 class="mb-3 text-lg font-semibold text-gray-900 dark:text-white">Latest bills</h2>
      {#each bills as bill (bill.id)}
        <a class="flex items-center justify-between gap-4 border-b border-gray-100 py-2 text-sm text-gray-700 last:border-0 hover:text-primary-600 dark:border-gray-700 dark:text-gray-300" href="/bills/{bill.id}">
          <span>{bill.number} · {day(bill.issueDate)}</span>
          <span class="flex items-center gap-3">{money(bill.type === 'credit_note' ? -bill.total : bill.total, bill.currency)} <Badge variant={badge(bill).variant}>{badge(bill).label}</Badge></span>
        </a>
      {:else}
        <p class="text-sm text-gray-500">No bills yet</p>
      {/each}
    </Card>
  {/if}
</div>

<ConfirmModal bind:open={confirming} title="Delete Supplier" message="Delete {supplier?.name}?" confirmLabel="Delete" on:confirm={remove} on:cancel={() => (confirming = false)} />
