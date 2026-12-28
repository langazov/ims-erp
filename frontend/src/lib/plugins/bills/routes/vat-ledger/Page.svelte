<script lang="ts">
  import { fitTable } from '$lib/shared/actions/fitTable';
  import Link from '$lib/shared/components/display/Link.svelte';
  import { decimal, t } from '$lib/i18n';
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
      error = errorMessage(err, t('The purchase ledger could not be loaded'));
    }
  }

  onMount(() => void load());
</script>

<svelte:head><title>{t('Purchase Ledger')} | ERP System</title></svelte:head>

<div class="page-container flex flex-col gap-5">
  <div class="flex flex-wrap items-end justify-between gap-3">
    <div>
      <h1 class="page-title">{t('Purchase Ledger')}</h1>
      <p class="text-sm text-gray-500 dark:text-gray-400">{t('Approved bills and the VAT you can deduct{0}', ledger ? t(', in {0}', ledger.currency) : '')}</p>
    </div>
    <div class="flex items-end gap-3">
      <input class="rounded-lg border border-gray-300 bg-white px-4 py-2 dark:border-gray-600 dark:bg-gray-800 dark:text-gray-100" type="month" aria-label={t('Month')} bind:value={period} onchange={load} />
      <Button variant="secondary" disabled={!ledger?.entries?.length} on:click={() => ledger && saveFile(`purchase-ledger-${ledger.period}.csv`, '\uFEFF' + ledgerCsv(ledger), 'text/csv;charset=utf-8')}>{t('Export CSV')}</Button>
    </div>
  </div>
  {#if error}<Alert variant="error">{error}</Alert>{/if}
  {#if ledger?.entries}
    {#if ledger.total.selfAssessedBase}
      <Alert variant="info">{t('For the bills under "{0}" you must work out the VAT yourself and report it. The system does not do this.', ledgerColumns[6].label)}</Alert>
    {/if}
    <div class="overflow-x-auto rounded-lg border border-gray-200 bg-white dark:border-gray-700 dark:bg-gray-800">
      <table use:fitTable class="w-full text-sm text-gray-700 dark:text-gray-300">
        <thead class="bg-gray-50 text-xs text-gray-500 dark:bg-gray-900/40">
          <tr><th class="p-3 text-left">{t('Date')}</th><th class="p-3 text-left">{t('Number')}</th><th class="p-3 text-left">{t('Supplier')}</th>{#each ledgerColumns as column (column.key)}<th class="p-3 text-right">{column.label}</th>{/each}</tr>
        </thead>
        <tbody>
          {#each ledger.entries as entry (entry.id)}
            <tr class="border-t border-gray-100 dark:border-gray-700">
              <td class="whitespace-nowrap p-3">{day(entry.issueDate)}</td>
              <td class="p-3"><Link class="text-primary-600 hover:underline" href="/bills/{entry.id}">{entry.number}</Link></td>
              <td class="p-3">{entry.supplier}<br /><span class="text-xs text-gray-500">{entry.vatNumber}</span></td>
              {#each ledgerColumns as column (column.key)}<td class="p-3 text-right">{decimal(entry[column.key])}</td>{/each}
            </tr>
          {:else}
            <tr><td class="p-8 text-center text-gray-500" colspan={3 + ledgerColumns.length}>{t('No approved bills in this month')}</td></tr>
          {/each}
        </tbody>
        <tfoot class="border-t border-gray-300 font-semibold dark:border-gray-600">
          <tr><td class="p-3" colspan="3">{t('Total')}</td>{#each ledgerColumns as column (column.key)}<td class="p-3 text-right">{decimal(ledger.total[column.key])}</td>{/each}</tr>
        </tfoot>
      </table>
    </div>
  {/if}
</div>
