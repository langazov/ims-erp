<script lang="ts">
  import Link from '$lib/shared/components/display/Link.svelte';
  import { label, t, value as text } from '$lib/i18n';
  import { onMount } from 'svelte';
  import Alert from '$lib/shared/components/display/Alert.svelte';
  import Badge from '$lib/shared/components/display/Badge.svelte';
  import Checkbox from '$lib/shared/components/forms/Checkbox.svelte';
  import Pagination from '$lib/shared/components/data/Pagination.svelte';
  import Table from '$lib/shared/components/data/Table.svelte';
  import { errorMessage } from '$lib/shared/api';
  import { getDisputes, type Dispute } from '$lib/shared/api/stripe';
  import { latest } from '$lib/shared/utils/latest';
  import { day, money, stripeVariant } from '../../display';

  const newest = latest();
  const columns = [
    { key: 'paymentNumber', label: t('Payment') },
    { key: 'clientName', label: t('Client') },
    { key: 'invoiceNumber', label: t('Invoice') },
    { key: 'amount', label: t('Amount'), align: 'right' as const },
    { key: 'reason', label: t('Reason') },
    { key: 'status', label: t('Status') },
    { key: 'replyBy', label: t('Reply by') },
    { key: 'stripeUrl', label: '' }
  ];
  let disputes: Dispute[] = $state([]);
  let onlyOpen = $state(false);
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
      const result = await newest(getDisputes({ open: onlyOpen || undefined, page, pageSize }));
      [disputes, total, totalPages] = [result.data, result.total, result.totalPages];
    } catch (err) {
      error = errorMessage(err, t('The disputes could not be loaded'));
    } finally {
      loading = false;
    }
  }

  onMount(() => void load());
</script>

<svelte:head><title>{t('Disputes')} | ERP System</title></svelte:head>

<div class="mx-auto flex max-w-6xl flex-col gap-6 p-6">
  <div>
    <h1 class="text-2xl font-bold text-gray-900 dark:text-white">{t('Disputes')}</h1>
    <p class="text-sm text-gray-500 dark:text-gray-400">{t('Payments that clients contested at their bank. Reply in Stripe before the deadline, otherwise the money is lost. The invoice stays paid until a dispute is lost.')}</p>
  </div>
  {#if error}<Alert variant="error">{error}</Alert>{/if}
  <Checkbox id="only-open" label={t('Only open ones')} bind:checked={onlyOpen} on:change={() => load()} />
  <Table {columns} data={disputes} {loading} emptyMessage={t('No disputes')}>
    <svelte:fragment slot="cell" let:row let:column let:value>
      {#if column.key === 'paymentNumber'}<Link class="font-medium text-primary-600 hover:underline" href="/payments/{row.paymentId}">{row.paymentNumber}</Link>
      {:else if column.key === 'invoiceNumber'}<Link class="text-primary-600 hover:underline" href="/invoices/{row.invoiceId}">{row.invoiceNumber}</Link>
      {:else if column.key === 'amount'}{money(row.amount, row.currency)}
      {:else if column.key === 'reason'}{text(row.reason)}
      {:else if column.key === 'status'}<Badge variant={stripeVariant(row.status)}>{label(row.status)}</Badge>
      {:else if column.key === 'replyBy'}<span class:font-semibold={row.needsReply} class:text-red-600={row.needsReply}>{row.needsReply ? day(row.replyBy) : '—'}</span>
      {:else if column.key === 'stripeUrl'}{#if row.stripeUrl}<a class="text-primary-600 hover:underline" href={row.stripeUrl} target="_blank" rel="noopener noreferrer">{row.needsReply ? t('Reply in Stripe') : t('Open in Stripe')}</a>{/if}
      {:else}{value || '—'}{/if}
    </svelte:fragment>
  </Table>
  {#if totalPages > 1}
    <Pagination currentPage={page} {totalPages} totalItems={total} bind:pageSize on:pageChange={(event) => load(event.detail)} />
  {/if}
</div>
