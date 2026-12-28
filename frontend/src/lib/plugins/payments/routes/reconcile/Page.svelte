<script lang="ts">
  import { fitTable } from '$lib/shared/actions/fitTable';
  import Link from '$lib/shared/components/display/Link.svelte';
  import { label, locale, plural, t } from '$lib/i18n';
  import { onMount } from 'svelte';
  import Alert from '$lib/shared/components/display/Alert.svelte';
  import Badge from '$lib/shared/components/display/Badge.svelte';
  import Button from '$lib/shared/components/forms/Button.svelte';
  import Card from '$lib/shared/components/layout/Card.svelte';
  import EmptyState from '$lib/shared/components/display/EmptyState.svelte';
  import Input from '$lib/shared/components/forms/Input.svelte';
  import Spinner from '$lib/shared/components/display/Spinner.svelte';
  import { errorMessage } from '$lib/shared/api';
  import { getPayments, type Payment } from '$lib/shared/api/payments';
  import { loadAll, saveFile, toCsv } from '$lib/shared/utils/files';
  import { may } from '$lib/shared/stores/permissions';
  import { latest } from '$lib/shared/utils/latest';
  import { amounts, money, onItsWay, received, statusVariant, totals } from '../../display';
  import { methodLabels } from '../../methods';

  const seesBank = may('bank:view');
  const newest = latest();
  const localDay = (moment: Date) => moment.toLocaleDateString('sv-SE');
  const dayOf = (p: Payment) => localDay(new Date(p.paidAt ?? p.createdAt));

  let dateFrom = $state(localDay(new Date(Date.now() - 30 * 86_400_000)));
  let dateTo = $state(localDay(new Date()));
  let payments: Payment[] = $state([]);
  let loading = $state(true);
  let error = $state('');

  const currency = (p: Payment) => p.currency;
  const summary = $derived([
    { name: t('Received##payments'), text: amounts(totals(payments, received, currency)), count: payments.filter((p) => received(p) > 0).length },
    { name: t('On its way'), text: amounts(totals(payments, onItsWay, currency)), count: payments.filter((p) => onItsWay(p) > 0).length },
    { name: t('Stripe fees'), text: amounts(totals(payments, (p) => p.fee, (p) => p.settlementCurrency)), count: payments.filter((p) => p.fee > 0).length }
  ]);
  const days = $derived(
    [...new Set(payments.map(dayOf))].sort().reverse().map((date) => {
      const list = payments.filter((p) => dayOf(p) === date);
      return { date, list, received: totals(list, received, currency) };
    })
  );

  async function load() {
    loading = true;
    error = '';
    try {
      payments = await newest(loadAll((page, pageSize) => getPayments({ page, pageSize, dateFrom, dateTo })));
    } catch (err) {
      error = errorMessage(err, t('Failed to load payments'));
    } finally {
      loading = false;
    }
  }

  function handleExport() {
    const rows = payments.map((p) => [p.paymentNumber, p.invoiceNumber, p.clientName, p.amount, p.refundedAmount, p.lostAmount, p.currency, methodLabels[p.method] ?? p.method, label(p.status, 'n'), dayOf(p),
      p.settlementCurrency ? p.fee : '', p.settlementCurrency ? p.netAmount : '', p.settlementCurrency]);
    const head = [t('Payment'), t('Invoice'), t('Client'), t('Amount'), label('refunded', 'n'), t('Lost in disputes'), t('Currency'), t('Method'), t('Status'), t('Date'), t('Fee'), t('Net'), t('Currency of the fee')];
    saveFile(`payments-${dateFrom}-${dateTo}.csv`, toCsv([head, ...rows]));
  }

  const heading = (date: string) => new Date(`${date}T12:00:00`).toLocaleDateString(locale, { weekday: 'long', year: 'numeric', month: 'long', day: 'numeric' });

  onMount(load);
</script>

<svelte:head><title>{t('Payment Reconciliation')} | ERP System</title></svelte:head>

<div class="page-container flex flex-col gap-5">
  <div class="flex flex-wrap items-end justify-between gap-3">
    <div>
      <h1 class="page-title">{t('Payment Reconciliation')}</h1>
      <p class="page-description">
        {t('Payments by day. Stripe sends its money in payouts:')}
        <Link class="text-primary-600 hover:underline" href="/payments/payouts">{t('Payouts')}</Link>
        {#if $seesBank}· <Link class="text-primary-600 hover:underline" href="/bank/transactions?state=open">{t('Open bank transactions')}</Link>{/if}
      </p>
    </div>
    <div class="flex flex-wrap items-end gap-3">
      <Input id="dateFrom" label={t('From')} type="date" bind:value={dateFrom} on:change={load} />
      <Input id="dateTo" label={t('To')} type="date" bind:value={dateTo} on:change={load} />
      <Button variant="secondary" disabled={payments.length === 0} on:click={handleExport}>{t('Export')}</Button>
    </div>
  </div>

  {#if error}<Alert variant="error">{error}</Alert>{/if}

  {#if loading}
    <div class="flex justify-center py-16"><Spinner size="lg" /></div>
  {:else}
    <div class="grid grid-cols-1 gap-4 sm:grid-cols-3">
      {#each summary as item (item.name)}
        <Card>
          <p class="text-sm text-gray-500 dark:text-gray-400">{item.name}</p>
          <p class="text-xl font-bold text-gray-900 dark:text-white">{item.text}</p>
          <p class="text-xs text-gray-500 dark:text-gray-400">{plural(item.count, '{0} payment', '{0} payments')}</p>
        </Card>
      {/each}
    </div>

    {#each days as { date, list, received: sum } (date)}
      <section>
        <div class="mb-2 flex items-baseline justify-between">
          <h2 class="font-semibold text-gray-900 dark:text-white">{heading(date)}</h2>
          <span class="text-sm font-semibold text-green-700 dark:text-green-400">{amounts(sum)}</span>
        </div>
        <Card>
          <div class="overflow-x-auto">
            <table use:fitTable class="w-full text-left text-sm text-gray-700 dark:text-gray-300">
              <thead class="text-xs text-gray-500">
                <tr>
                  <th class="p-2">{t('Payment #')}</th>
                  <th class="p-2">{t('Client')}</th>
                  <th class="p-2">{t('Method')}</th>
                  <th class="p-2">{t('Status')}</th>
                  <th class="p-2 text-right">{t('Amount')}</th>
                  <th class="p-2 text-right">{t('Fee')}</th>
                  <th class="p-2 text-right">{t('Net')}</th>
                  <th class="p-2">{t('Payout')}</th>
                </tr>
              </thead>
              <tbody>
                {#each list as p (p.id)}
                  <tr class="border-t border-gray-100 dark:border-gray-700">
                    <td class="p-2"><Link class="text-primary-600 hover:underline" href="/payments/{p.id}">{p.paymentNumber}</Link></td>
                    <td class="p-2">{p.clientName}</td>
                    <td class="p-2">{methodLabels[p.method] ?? p.method}</td>
                    <td class="p-2"><Badge variant={statusVariant(p.status)} dot>{label(p.status, 'n')}</Badge></td>
                    <td class="p-2 text-right font-medium">{money(p.amount, p.currency)}</td>
                    <td class="p-2 text-right">{p.settlementCurrency ? money(p.fee, p.settlementCurrency) : '—'}</td>
                    <td class="p-2 text-right">{p.settlementCurrency ? money(p.netAmount, p.settlementCurrency) : '—'}</td>
                    <td class="p-2">{#if p.payoutId}<Link class="text-primary-600 hover:underline" href="/payments/payouts/{p.payoutId}">{t('View')}</Link>{:else}—{/if}</td>
                  </tr>
                {/each}
              </tbody>
            </table>
          </div>
        </Card>
      </section>
    {:else}
      <EmptyState title={t('No payments to reconcile')} description={t('There are no payments in this period.')} icon="payments" />
    {/each}
  {/if}
</div>
