<script lang="ts">
  import Link from '$lib/shared/components/display/Link.svelte';
  import { label, server, t } from '$lib/i18n';
  import { onMount } from 'svelte';
  import { page } from '$lib/router';
  import Alert from '$lib/shared/components/display/Alert.svelte';
  import Badge from '$lib/shared/components/display/Badge.svelte';
  import Button from '$lib/shared/components/forms/Button.svelte';
  import Card from '$lib/shared/components/layout/Card.svelte';
  import Table from '$lib/shared/components/data/Table.svelte';
  import { errorMessage } from '$lib/shared/api';
  import { getPayout, type Payout, type PayoutLine } from '$lib/shared/api/stripe';
  import { saveFile, toCsv } from '$lib/shared/utils/files';
  import { day, money, stripeVariant } from '../../../display';

  const columns = [
    { key: 'createdAt', label: t('Date') },
    { key: 'kind', label: t('Type') },
    { key: 'paymentNumber', label: t('Payment') },
    { key: 'amount', label: t('Amount'), align: 'right' as const },
    { key: 'fee', label: t('Fee'), align: 'right' as const },
    { key: 'net', label: t('Net'), align: 'right' as const }
  ];
  let payout: (Payout & { lines: PayoutLine[] }) | null = $state(null);
  let error = $state('');

  const partsOf = (p: Payout): [string, number][] => [
    [t('Payments'), p.payments],
    [t('Refunds'), p.refunds],
    [t('Disputes'), p.disputes],
    [t('Fees'), -p.fees],
    [t('Other'), p.other]
  ];

  function exportLines() {
    if (!payout) return;
    const rows = payout.lines.map((l) => [l.createdAt.slice(0, 10), label(l.kind), l.paymentNumber, l.description, l.amount, l.fee, l.net, l.currency]);
    saveFile(`payout-${payout.arrivesAt.slice(0, 10)}.csv`, toCsv([[t('Date'), t('Type'), t('Payment'), t('Description'), t('Amount'), t('Fee'), t('Net'), t('Currency')], ...rows]));
  }

  onMount(async () => {
    try {
      payout = await getPayout($page.params.id);
      payout.lines ??= [];
    } catch (err) {
      error = errorMessage(err, t('The payout could not be loaded'));
    }
  });
</script>

<svelte:head><title>{t('Payout')} | ERP System</title></svelte:head>

<div class="mx-auto flex max-w-5xl flex-col gap-6 p-6">
  {#if error}<Alert variant="error">{error}</Alert>{/if}
  {#if payout}
    {@const currency = payout.currency}
    <div class="flex flex-wrap items-center justify-between gap-3">
      <div>
        <h1 class="text-2xl font-bold text-gray-900 dark:text-white">{t('Payout of {0}', day(payout.arrivesAt))}</h1>
        <p class="mt-1 flex items-center gap-2 text-sm text-gray-500 dark:text-gray-400"><Badge variant={stripeVariant(payout.status)}>{label(payout.status, 'n')}</Badge> {payout.stripeId}</p>
      </div>
      <div class="flex items-center gap-4">
        <span class="text-2xl font-bold text-gray-900 dark:text-white">{money(payout.amount, currency)}</span>
        <Button variant="secondary" disabled={!payout.lines.length} on:click={exportLines}>{t('Export')}</Button>
      </div>
    </div>
    {#if payout.problem}<Alert variant="error">{t('The bank did not accept the payout: {0}', server(payout.problem))}</Alert>{/if}
    {#if payout.itemized}
      <Card>
        <dl class="grid max-w-md grid-cols-2 gap-y-1 text-sm text-gray-700 dark:text-gray-300">
          {#each partsOf(payout) as [name, amount] (name)}
            {#if amount}<dt>{name}</dt><dd class="text-right">{money(amount, currency)}</dd>{/if}
          {/each}
          <dt class="border-t border-gray-200 pt-1 font-semibold dark:border-gray-700">{t('To the bank')}</dt>
          <dd class="border-t border-gray-200 pt-1 text-right font-semibold dark:border-gray-700">{money(payout.amount, currency)}</dd>
        </dl>
        {#if payout.difference}<div class="mt-3"><Alert variant="warning">{t('{0} of the payout is not explained by its transactions.', money(payout.difference, currency))}</Alert></div>{/if}
      </Card>
      <Table {columns} data={payout.lines}>
        <svelte:fragment slot="cell" let:row let:column let:value>
          {#if column.key === 'createdAt'}{day(value)}
          {:else if column.key === 'kind'}{label(row.kind)}
          {:else if column.key === 'paymentNumber'}
            {#if row.paymentId}<Link class="text-primary-600 hover:underline" href="/payments/{row.paymentId}">{row.paymentNumber}</Link>{:else}<span class="text-gray-500">{row.description || t('Not from this system')}</span>{/if}
          {:else}{money(value, row.currency)}{/if}
        </svelte:fragment>
      </Table>
    {:else}
      <Alert variant="info">
        {payout.automatic ? t('Stripe has not finished the list of transactions of this payout yet.') : t('Stripe lists the transactions of automatic payouts only. This one was started by hand.')}
      </Alert>
    {/if}
  {/if}
</div>
