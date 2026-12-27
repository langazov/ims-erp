<script lang="ts">
  import Link from '$lib/shared/components/display/Link.svelte';
  import { t } from '$lib/i18n';
  import { onMount } from 'svelte';
  import { goto } from '$lib/router';
  import Alert from '$lib/shared/components/display/Alert.svelte';
  import Button from '$lib/shared/components/forms/Button.svelte';
  import Input from '$lib/shared/components/forms/Input.svelte';
  import Pagination from '$lib/shared/components/data/Pagination.svelte';
  import Table from '$lib/shared/components/data/Table.svelte';
  import { errorMessage } from '$lib/shared/api';
  import { getSuppliers, type Supplier } from '$lib/shared/api/bills';
  import { latest } from '$lib/shared/utils/latest';
  import { canEdit } from '$lib/plugins/bills/display';

  const newest = latest();
  const columns = [
    { key: 'name', label: t('Name') },
    { key: 'vatNumber', label: t('VAT number') },
    { key: 'email', label: t('Email') },
    { key: 'iban', label: 'IBAN' }
  ];
  let suppliers: Supplier[] = $state([]);
  let search = $state('');
  let page = $state(1);
  let pageSize = $state(25);
  let total = $state(0);
  let totalPages = $state(1);
  let loading = $state(true);
  let error = $state('');

  async function load(toPage = 1) {
    page = toPage;
    loading = true;
    error = '';
    try {
      const result = await newest(getSuppliers({ search: search.trim(), page, pageSize, sortBy: 'name', sortOrder: 'asc' }));
      [suppliers, total, totalPages] = [result.data, result.total, result.totalPages];
    } catch (err) {
      error = errorMessage(err, t('The suppliers could not be loaded'));
    } finally {
      loading = false;
    }
  }

  onMount(() => void load());
</script>

<svelte:head><title>{t('Suppliers')} | ERP System</title></svelte:head>

<div class="mx-auto flex max-w-6xl flex-col gap-6 p-6">
  <div class="flex flex-wrap items-center justify-between gap-3">
    <div>
      <h1 class="text-2xl font-bold text-gray-900 dark:text-white">{t('Suppliers')}</h1>
      <p class="text-sm text-gray-500 dark:text-gray-400">{t('Companies that send you invoices. Senders of e-invoices are added on their own.')}</p>
    </div>
    {#if $canEdit}<Button needs="purchase:write" on:click={() => goto('/suppliers/new')}>{t('New Supplier')}</Button>{/if}
  </div>
  {#if error}<Alert variant="error">{error}</Alert>{/if}
  <form class="flex max-w-md items-end gap-3" onsubmit={(event) => { event.preventDefault(); load(); }}>
    <div class="flex-1"><Input id="search" type="search" placeholder={t('Search by name, VAT number or email')} bind:value={search} /></div>
    <Button type="submit" variant="secondary">{t('Search')}</Button>
  </form>
  <Table {columns} data={suppliers} {loading} emptyMessage={t('No suppliers found')}>
    <svelte:fragment slot="cell" let:row let:column let:value>
      {#if column.key === 'name'}<Link class="font-medium text-primary-600 hover:underline" href="/suppliers/{row.id}">{row.name}</Link>{:else}{value || '—'}{/if}
    </svelte:fragment>
  </Table>
  {#if totalPages > 1}
    <Pagination currentPage={page} {totalPages} totalItems={total} bind:pageSize on:pageChange={(event) => load(event.detail)} />
  {/if}
</div>
