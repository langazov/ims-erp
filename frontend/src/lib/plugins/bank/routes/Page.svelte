<script lang="ts">
  import Link from '$lib/shared/components/display/Link.svelte';
  import { plural, t } from '$lib/i18n';
  import { onMount } from 'svelte';
  import Alert from '$lib/shared/components/display/Alert.svelte';
  import Badge from '$lib/shared/components/display/Badge.svelte';
  import Button from '$lib/shared/components/forms/Button.svelte';
  import Table from '$lib/shared/components/data/Table.svelte';
  import { ApiError, errorMessage } from '$lib/shared/api';
  import { getBankAccounts, importStatement, setAutoMatch, type BankAccount } from '$lib/shared/api/bank';
  import { may } from '$lib/shared/stores/permissions';
  import { toast } from '$lib/shared/stores/toast';
  import { day, iban, money } from '../display';

  const canImport = may('bank:match');
  const columns = [
    { key: 'iban', label: t('IBAN') },
    { key: 'balanceOn', label: t('Last day') },
    { key: 'lines', label: t('Transactions'), align: 'right' as const },
    { key: 'openLines', label: t('Open##transactions'), align: 'right' as const },
    { key: 'missing', label: t('Status') },
    { key: 'balance', label: t('Balance'), align: 'right' as const },
    { key: 'autoMatch', label: t('Automatic matching') }
  ];
  let accounts: BankAccount[] = $state([]);
  let loading = $state(true);
  let importing = $state(false);
  let error = $state('');
  let question = $state('');
  let file: File | null = $state(null);
  let picker = $state<HTMLInputElement>();

  async function load() {
    loading = true;
    try {
      accounts = await getBankAccounts();
    } catch (err) {
      error = errorMessage(err, t('The bank accounts could not be loaded'));
    } finally {
      loading = false;
    }
  }

  function choose() {
    file = picker?.files?.[0] ?? null;
    if (picker) picker.value = '';
    void upload(false);
  }

  async function upload(confirm: boolean) {
    if (!file) return;
    importing = true;
    error = question = '';
    try {
      const { added, known } = await importStatement(file, confirm);
      file = null;
      const news = plural(added, '{0} new transaction', '{0} new transactions');
      toast.success(known ? t('{0}, {1} were already there', news, known) : news);
      await load();
    } catch (err) {
      if (err instanceof ApiError && err.status === 409 && !confirm) question = err.message;
      else error = errorMessage(err, t('The statement could not be imported'));
    } finally {
      importing = false;
    }
  }

  async function toggle(account: BankAccount, input: HTMLInputElement) {
    error = '';
    try {
      await setAutoMatch(account.id, input.checked);
      account.autoMatch = input.checked;
    } catch (err) {
      input.checked = account.autoMatch;
      error = errorMessage(err, t('The setting could not be changed'));
    }
  }

  onMount(load);
</script>

<svelte:head><title>{t('Bank accounts')} | ERP System</title></svelte:head>

<div class="page-container flex flex-col gap-5">
  <div class="flex flex-wrap items-center justify-between gap-3">
    <div>
      <h1 class="page-title">{t('Bank accounts')}</h1>
      <p class="text-sm text-gray-500 dark:text-gray-400">{t('Export a statement in MT940 format from your online banking and import it here. Periods may overlap.')}</p>
    </div>
    {#if $canImport}
      <input class="hidden" type="file" accept=".sta,.mt940,.940,.txt,.swi" aria-label={t('Bank statement')} bind:this={picker} onchange={choose} />
      <Button needs="bank:match" loading={importing} on:click={() => picker?.click()}>{t('Import Statement')}</Button>
    {/if}
  </div>
  {#if error}<Alert variant="error">{error}</Alert>{/if}
  {#if question}
    <Alert variant="warning">
      <p class="whitespace-pre-line">{question}</p>
      <div class="mt-3 flex flex-wrap gap-2">
        <Button size="sm" needs="bank:match" loading={importing} on:click={() => upload(true)}>{t('Import anyway')}</Button>
        <Button size="sm" variant="secondary" on:click={() => { question = ''; file = null; }}>{t('Cancel')}</Button>
      </div>
    </Alert>
  {/if}
  <Table {columns} data={accounts} {loading} emptyMessage={t('No statements imported yet')}>
    <svelte:fragment slot="cell" let:row let:column let:value>
      {#if column.key === 'iban'}
        <Link class="whitespace-nowrap font-medium text-primary-600 hover:underline" href="/bank/transactions?accountId={row.id}">{iban(row.iban)}</Link> <span class="text-gray-500 dark:text-gray-400">{row.currency}</span>
      {:else if column.key === 'openLines'}
        {#if row.openLines}<Link class="font-medium text-primary-600 hover:underline" href="/bank/transactions?accountId={row.id}&state=open">{row.openLines}</Link>{:else}0{/if}
      {:else if column.key === 'autoMatch'}
        <input type="checkbox" aria-label={t('Automatic matching')} disabled={!$canImport} checked={row.autoMatch} onchange={(event) => toggle(row, event.currentTarget)} />
      {:else if column.key === 'balanceOn'}{day(row.balanceOn)}
      {:else if column.key === 'balance'}<span class="font-semibold">{money(row.balance, row.currency)}</span>
      {:else if column.key === 'missing'}
        {#if row.missing}<Badge variant="red">{t('{0} missing', money(row.missing, row.currency))}</Badge>
        {:else}<Badge variant="green">{t('Complete##statement')}</Badge>{/if}
      {:else}{value}{/if}
    </svelte:fragment>
  </Table>
  {#if accounts.length}
    <p class="text-sm text-gray-500 dark:text-gray-400">{t('Automatic matching books new incoming transfers if the invoice number, the amount and the currency agree and only one invoice fits. Switch it on once the suggestions have been right for a month.')}</p>
  {/if}
  {#if accounts.some((account) => account.missing)}
    <Alert variant="info">{t('The balances of the statements do not agree with the transactions. Import the days in between. If a file was imported twice with different settings, transactions are there twice.')}</Alert>
  {/if}
</div>
