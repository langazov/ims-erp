<script lang="ts">
  import { t } from '$lib/i18n';
  import { onMount } from 'svelte';
  import { page as location } from '$lib/router';
  import Alert from '$lib/shared/components/display/Alert.svelte';
  import Button from '$lib/shared/components/forms/Button.svelte';
  import Input from '$lib/shared/components/forms/Input.svelte';
  import Select from '$lib/shared/components/forms/Select.svelte';
  import Pagination from '$lib/shared/components/data/Pagination.svelte';
  import Table from '$lib/shared/components/data/Table.svelte';
  import { errorMessage } from '$lib/shared/api';
  import { getBankAccounts, getBankLines, type BankLine } from '$lib/shared/api/bank';
  import { may } from '$lib/shared/stores/permissions';
  import { loadAll, saveFile, toCsv } from '$lib/shared/utils/files';
  import { latest } from '$lib/shared/utils/latest';
  import Badge from '$lib/shared/components/display/Badge.svelte';
  import MatchDialog from '../../components/MatchDialog.svelte';
  import { day, iban, money, target } from '../../display';

  const canMatch = may('bank:match');
  const newest = latest();
  const columns = [
    { key: 'bookedOn', label: t('Date') },
    { key: 'name', label: t('Other party') },
    { key: 'text', label: t('Description') },
    { key: 'amount', label: t('Amount'), align: 'right' as const },
    { key: 'matches', label: t('Matched with') }
  ];
  const states = [
    { value: '', label: t('All##transactions') },
    { value: 'open', label: t('Open##transactions') },
    { value: 'done', label: t('Matched##transactions') }
  ];
  const directions = [
    { value: '', label: t('In and out') },
    { value: 'in', label: t('Money in') },
    { value: 'out', label: t('Money out') }
  ];
  let accounts = $state([{ value: '', label: t('All accounts') }]);
  let lines: BankLine[] = $state([]);
  let accountId = $state($location.url.searchParams.get('accountId') ?? '');
  let direction = $state('');
  let progress = $state($location.url.searchParams.get('state') ?? '');
  let chosen: BankLine | null = $state(null);
  let exporting = $state(false);
  let search = $state('');
  let dateFrom = $state('');
  let dateTo = $state('');
  let page = $state(1);
  let pageSize = $state(25);
  let total = $state(0);
  let totalPages = $state(1);
  let loading = $state(true);
  let error = $state('');

  const filter = () => ({ accountId, direction, state: progress, search: search.trim(), dateFrom, dateTo });

  async function handleExport() {
    exporting = true;
    error = '';
    try {
      const all = await loadAll((page, pageSize) => getBankLines({ ...filter(), page, pageSize }));
      const head = [t('Date'), t('Other party'), t('IBAN'), t('Description'), t('Reference'), t('Amount'), t('Still open'), t('Currency'), t('Matched with')];
      const rows = all.map((l) => [l.bookedOn.slice(0, 10), l.name, l.iban, l.text, l.reference, l.amount, l.open, l.currency, l.matches.map(target).join(', ')]);
      saveFile('bank-transactions.csv', toCsv([head, ...rows]));
    } catch (err) {
      error = errorMessage(err, t('The transactions could not be loaded'));
    } finally {
      exporting = false;
    }
  }

  async function load(toPage = 1) {
    page = toPage;
    loading = true;
    error = '';
    try {
      const result = await newest(getBankLines({ ...filter(), page, pageSize }));
      [lines, total, totalPages] = [result.data, result.total, result.totalPages];
    } catch (err) {
      error = errorMessage(err, t('The transactions could not be loaded'));
    } finally {
      loading = false;
    }
  }

  onMount(async () => {
    void load();
    try {
      const list = await getBankAccounts();
      accounts = [accounts[0], ...list.map((account) => ({ value: account.id, label: `${iban(account.iban)} ${account.currency}` }))];
    } catch (err) {
      error = errorMessage(err, t('The bank accounts could not be loaded'));
    }
  });
</script>

<svelte:head><title>{t('Bank transactions')} | ERP System</title></svelte:head>

<div class="page-container flex flex-col gap-5">
  <div class="flex flex-wrap items-center justify-between gap-3">
    <h1 class="page-title">{t('Bank transactions')}</h1>
    <Button variant="secondary" disabled={total === 0} loading={exporting} on:click={handleExport}>{t('Export')}</Button>
  </div>
  {#if error}<Alert variant="error">{error}</Alert>{/if}
  <form class="flex flex-wrap items-end gap-3" onsubmit={(event) => { event.preventDefault(); load(); }}>
    <div class="w-80"><Select id="account" label={t('Account##bank')} options={accounts} bind:value={accountId} on:change={() => load()} /></div>
    <div class="w-40"><Select id="direction" label={t('Direction')} options={directions} bind:value={direction} on:change={() => load()} /></div>
    <div class="w-40"><Select id="state" label={t('Status')} options={states} bind:value={progress} on:change={() => load()} /></div>
    <Input id="dateFrom" label={t('From')} type="date" bind:value={dateFrom} on:change={() => load()} />
    <Input id="dateTo" label={t('To')} type="date" bind:value={dateTo} on:change={() => load()} />
    <div class="w-64"><Input id="search" type="search" placeholder={t('Search by name, text or IBAN')} bind:value={search} /></div>
    <Button type="submit" variant="secondary">{t('Search')}</Button>
  </form>
  <Table {columns} data={lines} {loading} emptyMessage={t('No transactions found')}>
    <svelte:fragment slot="cell" let:row let:column>
      {#if column.key === 'bookedOn'}<span class="whitespace-nowrap">{day(row.bookedOn)}</span>
      {:else if column.key === 'name'}
        <div>{row.name || '—'}</div>
        {#if row.iban}<div class="text-xs text-gray-500 dark:text-gray-400">{iban(row.iban)}</div>{/if}
      {:else if column.key === 'text'}
        <div class="break-words">{row.text || '—'}</div>
        {#if row.reference}<div class="text-xs text-gray-500 dark:text-gray-400">{row.reference}</div>{/if}
      {:else if column.key === 'matches'}
        {#each row.matches as match (match.id)}<div class="break-words">{target(match)}</div>{/each}
        {#if !row.done && row.matches.length}<Badge variant="yellow">{t('Still open: {0}', money(row.open, row.currency))}</Badge>{/if}
        {#if $canMatch}
          <Button size="sm" variant={row.done ? 'ghost' : 'secondary'} needs="bank:match" on:click={() => (chosen = row)}>{row.done ? t('Change') : t('Match##bank')}</Button>
        {:else if !row.matches.length}{t('Open##transactions')}{/if}
      {:else}
        <span class="whitespace-nowrap font-medium {row.amount > 0 ? 'text-green-700 dark:text-green-400' : ''}">{money(row.amount, row.currency)}</span>
      {/if}
    </svelte:fragment>
  </Table>
  {#if totalPages > 1}
    <Pagination currentPage={page} {totalPages} totalItems={total} bind:pageSize on:pageChange={(event) => load(event.detail)} />
  {/if}
</div>

<MatchDialog bind:line={chosen} onchange={(line) => (lines = lines.map((old) => (old.id === line.id ? line : old)))} />
