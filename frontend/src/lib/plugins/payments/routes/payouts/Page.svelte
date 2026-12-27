<script lang="ts">
  import Link from '$lib/shared/components/display/Link.svelte';
  import { label, locale, t } from '$lib/i18n';
  import { onMount } from 'svelte';
  import Alert from '$lib/shared/components/display/Alert.svelte';
  import Badge from '$lib/shared/components/display/Badge.svelte';
  import Card from '$lib/shared/components/layout/Card.svelte';
  import Pagination from '$lib/shared/components/data/Pagination.svelte';
  import Table from '$lib/shared/components/data/Table.svelte';
  import { errorMessage } from '$lib/shared/api';
  import { getPayouts, getStripeFees, type MonthlyFee, type Payout } from '$lib/shared/api/stripe';
  import { latest } from '$lib/shared/utils/latest';
  import { day, money, stripeVariant } from '../../display';

  const newest = latest();
  const columns = [
    { key: 'arrivesAt', label: t('Arrives') },
    { key: 'status', label: t('Status') },
    { key: 'payments', label: t('Payments'), align: 'right' as const },
    { key: 'refunds', label: t('Refunds'), align: 'right' as const },
    { key: 'disputes', label: t('Disputes'), align: 'right' as const },
    { key: 'fees', label: t('Fees'), align: 'right' as const },
    { key: 'amount', label: t('To the bank'), align: 'right' as const }
  ];
  let payouts: Payout[] = $state([]);
  let fees: MonthlyFee[] = $state([]);
  let page = $state(1);
  let pageSize = $state(20);
  let total = $state(0);
  let totalPages = $state(1);
  let loading = $state(true);
  let error = $state('');

  async function load(toPage = 1) {
    page = toPage;
    loading = true;
    error = '';
    try {
      const result = await newest(getPayouts({ page, pageSize }));
      [payouts, total, totalPages] = [result.data, result.total, result.totalPages];
    } catch (err) {
      error = errorMessage(err, t('The payouts could not be loaded'));
    } finally {
      loading = false;
    }
  }

  const month = (key: string) => new Date(`${key}-01T00:00:00Z`).toLocaleDateString(locale, { year: 'numeric', month: 'long', timeZone: 'UTC' });

  onMount(async () => {
    void load();
    try {
      fees = await getStripeFees();
    } catch (err) {
      error = errorMessage(err);
    }
  });
</script>

<svelte:head><title>{t('Payouts')} | ERP System</title></svelte:head>

<div class="mx-auto flex max-w-6xl flex-col gap-6 p-6">
  <div>
    <h1 class="text-2xl font-bold text-gray-900 dark:text-white">{t('Payouts')}</h1>
    <p class="text-sm text-gray-500 dark:text-gray-400">{t('What Stripe sent to your bank account and what it consists of. Match these amounts with your bank statement.')}</p>
  </div>
  {#if error}<Alert variant="error">{error}</Alert>{/if}
  <Table {columns} data={payouts} {loading} emptyMessage={t('No payouts yet')}>
    <svelte:fragment slot="cell" let:row let:column let:value>
      {#if column.key === 'arrivesAt'}
        <Link class="font-medium text-primary-600 hover:underline" href="/payments/payouts/{row.id}">{day(row.arrivesAt)}</Link>
      {:else if column.key === 'status'}
        <Badge variant={stripeVariant(row.status)}>{label(row.status, 'n')}</Badge>
      {:else if column.key === 'amount'}
        <span class="font-semibold">{money(row.amount, row.currency)}</span>
      {:else if row.itemized}
        {money(column.key === 'fees' ? -value : value, row.currency)}
      {:else}
        —
      {/if}
    </svelte:fragment>
  </Table>
  {#if totalPages > 1}
    <Pagination currentPage={page} {totalPages} totalItems={total} bind:pageSize on:pageChange={(event) => load(event.detail)} />
  {/if}
  {#if fees.length}
    <Card>
      <h2 class="mb-1 text-lg font-semibold text-gray-900 dark:text-white">{t('Stripe fees by month')}</h2>
      <p class="mb-3 text-sm text-gray-500 dark:text-gray-400">{t('Compare them with the invoice that Stripe sends you each month. Transactions that are not paid out yet are missing.')}</p>
      <dl class="grid max-w-md grid-cols-2 gap-y-1 text-sm text-gray-700 dark:text-gray-300">
        {#each fees as fee (fee.month + fee.currency)}
          <dt>{month(fee.month)}</dt>
          <dd class="text-right font-medium">{money(fee.total, fee.currency)}</dd>
        {/each}
      </dl>
    </Card>
  {/if}
</div>
