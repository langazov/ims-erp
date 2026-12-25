<script lang="ts">
  import { onMount } from 'svelte';
  import Alert from '$lib/shared/components/display/Alert.svelte';
  import Button from '$lib/shared/components/forms/Button.svelte';
  import { errorMessage } from '$lib/shared/api';
  import { getVatLedger, type VatLedger } from '$lib/shared/api/bills';
  import { saveFile } from '$lib/shared/utils/files';
  import { latest } from '$lib/shared/utils/latest';
  import { ledgerColumns, ledgerCsv } from '../../form';
  import { day, today } from '../../display';

  const newest = latest();
  let period = $state(today().slice(0, 7));
  let ledger = $state<VatLedger | null>(null);
  let error = $state('');

  async function load() {
    if (!period) return;
    error = '';
    try {
      ledger = await newest(getVatLedger(period));
    } catch (err) {
      error = errorMessage(err, 'The purchase ledger could not be loaded');
    }
  }

  onMount(() => void load());
</script>

<svelte:head><title>Purchase Ledger | ERP System</title></svelte:head>

<div class="mx-auto flex max-w-7xl flex-col gap-6 p-6">
  <div class="flex flex-wrap items-end justify-between gap-3">
    <div>
      <h1 class="text-2xl font-bold text-gray-900 dark:text-white">Purchase Ledger</h1>
      <p class="text-sm text-gray-500 dark:text-gray-400">Approved bills and the VAT you can deduct{ledger ? `, in ${ledger.currency}` : ''}</p>
    </div>
    <div class="flex items-end gap-3">
      <input class="rounded-lg border border-gray-300 bg-white px-4 py-2 dark:border-gray-600 dark:bg-gray-800 dark:text-gray-100" type="month" aria-label="Month" bind:value={period} onchange={load} />
      <Button variant="secondary" disabled={!ledger?.entries?.length} on:click={() => ledger && saveFile(`purchase-ledger-${ledger.period}.csv`, '\uFEFF' + ledgerCsv(ledger), 'text/csv;charset=utf-8')}>Export CSV</Button>
    </div>
  </div>
  {#if error}<Alert variant="error">{error}</Alert>{/if}
  {#if ledger?.entries}
    {#if ledger.total.selfAssessedBase}
      <Alert variant="info">For the bills under "{ledgerColumns[6].label}" you must work out the VAT yourself and report it. The system does not do this.</Alert>
    {/if}
    <div class="overflow-x-auto rounded-xl border border-gray-200 bg-white dark:border-gray-700 dark:bg-gray-800">
      <table class="w-full text-sm text-gray-700 dark:text-gray-300">
        <thead class="bg-gray-50 text-xs text-gray-500 dark:bg-gray-900/40">
          <tr><th class="p-3 text-left">Date</th><th class="p-3 text-left">Number</th><th class="p-3 text-left">Supplier</th>{#each ledgerColumns as column (column.key)}<th class="p-3 text-right">{column.label}</th>{/each}</tr>
        </thead>
        <tbody>
          {#each ledger.entries as entry (entry.id)}
            <tr class="border-t border-gray-100 dark:border-gray-700">
              <td class="whitespace-nowrap p-3">{day(entry.issueDate)}</td>
              <td class="p-3"><a class="text-primary-600 hover:underline" href="/bills/{entry.id}">{entry.number}</a></td>
              <td class="p-3">{entry.supplier}<br /><span class="text-xs text-gray-500">{entry.vatNumber}</span></td>
              {#each ledgerColumns as column (column.key)}<td class="p-3 text-right">{entry[column.key].toFixed(2)}</td>{/each}
            </tr>
          {:else}
            <tr><td class="p-8 text-center text-gray-500" colspan={3 + ledgerColumns.length}>No approved bills in this month</td></tr>
          {/each}
        </tbody>
        <tfoot class="border-t border-gray-300 font-semibold dark:border-gray-600">
          <tr><td class="p-3" colspan="3">Total</td>{#each ledgerColumns as column (column.key)}<td class="p-3 text-right">{ledger.total[column.key].toFixed(2)}</td>{/each}</tr>
        </tfoot>
      </table>
    </div>
  {/if}
</div>
