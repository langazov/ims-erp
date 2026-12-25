<script lang="ts">
  import { onMount } from 'svelte';
  import { goto } from '$lib/router';
  import Alert from '$lib/shared/components/display/Alert.svelte';
  import Badge from '$lib/shared/components/display/Badge.svelte';
  import Button from '$lib/shared/components/forms/Button.svelte';
  import Input from '$lib/shared/components/forms/Input.svelte';
  import Select from '$lib/shared/components/forms/Select.svelte';
  import Pagination from '$lib/shared/components/data/Pagination.svelte';
  import Table from '$lib/shared/components/data/Table.svelte';
  import { errorMessage } from '$lib/shared/api';
  import { getBills, getBillStats, importBill, type Bill, type BillStats } from '$lib/shared/api/bills';
  import { toast } from '$lib/shared/stores/toast';
  import { latest } from '$lib/shared/utils/latest';
  import { badge, canEdit, day, money } from '../display';

  const newest = latest();
  const columns = [
    { key: 'number', label: 'Number' },
    { key: 'supplier', label: 'Supplier' },
    { key: 'issueDate', label: 'Issued' },
    { key: 'dueDate', label: 'Due' },
    { key: 'total', label: 'Total', align: 'right' as const },
    { key: 'status', label: 'Status' }
  ];
  const statuses = [
    { value: '', label: 'All statuses' },
    { value: 'received', label: 'To approve' },
    { value: 'approved', label: 'To pay' },
    { value: 'overdue', label: 'Overdue' },
    { value: 'paid', label: 'Paid' },
    { value: 'rejected', label: 'Rejected' }
  ];
  let bills: Bill[] = $state([]);
  let stats = $state<BillStats | null>(null);
  let search = $state('');
  let status = $state('');
  let page = $state(1);
  let pageSize = $state(25);
  let total = $state(0);
  let totalPages = $state(1);
  let loading = $state(true);
  let uploading = $state(false);
  let error = $state('');
  let picker = $state<HTMLInputElement>();
  const toPay = $derived(Object.entries(stats?.toPay ?? {}).map(([currency, amount]) => money(amount, currency)).join(' + '));

  async function load(toPage = 1) {
    page = toPage;
    loading = true;
    error = '';
    try {
      const result = await newest(getBills({ search: search.trim(), status, page, pageSize }));
      [bills, total, totalPages] = [result.data, result.total, result.totalPages];
    } catch (err) {
      error = errorMessage(err, 'The bills could not be loaded');
    } finally {
      loading = false;
    }
  }

  async function upload() {
    const file = picker?.files?.[0];
    if (!picker || !file) return;
    uploading = true;
    error = '';
    try {
      const bill = await importBill(file);
      toast.success(`Bill ${bill.number} received`);
      goto(`/bills/${bill.id}`);
    } catch (err) {
      error = errorMessage(err, 'The e-invoice could not be read');
    } finally {
      uploading = false;
      if (picker) picker.value = '';
    }
  }

  onMount(() => {
    void load();
    getBillStats().then((loaded) => (stats = loaded)).catch(() => {});
  });
</script>

<svelte:head><title>Bills | ERP System</title></svelte:head>

<div class="mx-auto flex max-w-6xl flex-col gap-6 p-6">
  <div class="flex flex-wrap items-center justify-between gap-3">
    <div>
      <h1 class="text-2xl font-bold text-gray-900 dark:text-white">Bills</h1>
      <p class="text-sm text-gray-500 dark:text-gray-400">
        Invoices from your suppliers{#if stats?.received} · {stats.received} to approve{/if}{#if stats?.overdue} · {stats.overdue} overdue{/if}{#if toPay} · {toPay} to pay{/if}
      </p>
    </div>
    <div class="flex flex-wrap gap-2">
      <Button variant="secondary" on:click={() => goto('/bills/vat-ledger')}>Purchase Ledger</Button>
      {#if $canEdit}
        <input class="hidden" type="file" accept=".xml,application/xml,text/xml" aria-label="E-invoice file" bind:this={picker} onchange={upload} />
        <Button variant="secondary" loading={uploading} on:click={() => picker?.click()}>Upload E-Invoice</Button>
        <Button on:click={() => goto('/bills/new')}>New Bill</Button>
      {/if}
    </div>
  </div>
  {#if error}<Alert variant="error">{error}</Alert>{/if}
  <form class="flex flex-wrap items-end gap-3" onsubmit={(event) => { event.preventDefault(); load(); }}>
    <div class="w-72"><Input id="search" type="search" placeholder="Search by number or supplier" bind:value={search} /></div>
    <div class="w-44"><Select id="status" options={statuses} bind:value={status} on:change={() => load()} /></div>
    <Button type="submit" variant="secondary">Search</Button>
  </form>
  <Table {columns} data={bills} {loading} emptyMessage="No bills found">
    <svelte:fragment slot="cell" let:row let:column let:value>
      {#if column.key === 'number'}<a class="font-medium text-primary-600 hover:underline" href="/bills/{row.id}">{row.number}</a>
      {:else if column.key === 'supplier'}{row.seller?.name ?? '—'}
      {:else if column.key === 'issueDate' || column.key === 'dueDate'}{day(value)}
      {:else if column.key === 'total'}{money(row.type === 'credit_note' ? -row.total : row.total, row.currency)}
      {:else}<Badge variant={badge(row).variant}>{badge(row).label}</Badge>{/if}
    </svelte:fragment>
  </Table>
  {#if totalPages > 1}
    <Pagination currentPage={page} {totalPages} totalItems={total} bind:pageSize on:pageChange={(event) => load(event.detail)} />
  {/if}
</div>
