<script lang="ts">
  import Link from '$lib/shared/components/display/Link.svelte';
  import { t } from '$lib/i18n';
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
    { key: 'number', label: t('Number') },
    { key: 'supplier', label: t('Supplier') },
    { key: 'issueDate', label: t('Issued') },
    { key: 'dueDate', label: t('Due') },
    { key: 'total', label: t('Total'), align: 'right' as const },
    { key: 'status', label: t('Status') }
  ];
  const statuses = [
    { value: '', label: t('All statuses') },
    { value: 'received', label: t('To approve') },
    { value: 'approved', label: t('To pay') },
    { value: 'overdue', label: t('Overdue') },
    { value: 'paid', label: t('Paid') },
    { value: 'rejected', label: t('Rejected') }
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
      error = errorMessage(err, t('The bills could not be loaded'));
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
      toast.success(t('Bill {0} received', bill.number));
      goto(`/bills/${bill.id}`);
    } catch (err) {
      error = errorMessage(err, t('The e-invoice could not be read'));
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

<svelte:head><title>{t('Bills')} | ERP System</title></svelte:head>

<div class="mx-auto flex max-w-6xl flex-col gap-6 p-6">
  <div class="flex flex-wrap items-center justify-between gap-3">
    <div>
      <h1 class="text-2xl font-bold text-gray-900 dark:text-white">{t('Bills')}</h1>
      <p class="text-sm text-gray-500 dark:text-gray-400">
        {t('Invoices from your suppliers')}{#if stats?.received} {t('· {0} to approve', stats.received)}{/if}{#if stats?.overdue} {t('· {0} overdue', stats.overdue)}{/if}{#if toPay} {t('· {0} to pay', toPay)}{/if}
      </p>
    </div>
    <div class="flex flex-wrap gap-2">
      <Button variant="secondary" on:click={() => goto('/bills/vat-ledger')}>{t('Purchase Ledger')}</Button>
      {#if $canEdit}
        <input class="hidden" type="file" accept=".xml,application/xml,text/xml" aria-label={t('E-invoice file')} bind:this={picker} onchange={upload} />
        <Button needs="purchase:write" variant="secondary" loading={uploading} on:click={() => picker?.click()}>{t('Upload E-Invoice')}</Button>
        <Button needs="purchase:write" on:click={() => goto('/bills/new')}>{t('New Bill')}</Button>
      {/if}
    </div>
  </div>
  {#if error}<Alert variant="error">{error}</Alert>{/if}
  <form class="flex flex-wrap items-end gap-3" onsubmit={(event) => { event.preventDefault(); load(); }}>
    <div class="w-72"><Input id="search" type="search" placeholder={t('Search by number or supplier')} bind:value={search} /></div>
    <div class="w-44"><Select id="status" options={statuses} bind:value={status} on:change={() => load()} /></div>
    <Button type="submit" variant="secondary">{t('Search')}</Button>
  </form>
  <Table {columns} data={bills} {loading} emptyMessage={t('No bills found')}>
    <svelte:fragment slot="cell" let:row let:column let:value>
      {#if column.key === 'number'}<Link class="font-medium text-primary-600 hover:underline" href="/bills/{row.id}">{row.number}</Link>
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
