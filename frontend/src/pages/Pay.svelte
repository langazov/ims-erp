<script lang="ts">
  import { locale, t } from '$lib/i18n';
  import { onDestroy, onMount } from 'svelte';
  import { page } from '$lib/router';
  import Alert from '$lib/shared/components/display/Alert.svelte';
  import Button from '$lib/shared/components/forms/Button.svelte';
  import LanguageSwitch from '$lib/shared/components/forms/LanguageSwitch.svelte';
  import Spinner from '$lib/shared/components/display/Spinner.svelte';
  import { errorMessage } from '$lib/shared/api';
  import { getPayPage, getPayPdf, openPayCheckout, refreshPayPage, type PayPage } from '$lib/shared/api/pay';
  import { saveFile } from '$lib/shared/utils/files';

  // Stripe sends the client back here, often before the payment is known
  const CHECKS = 5;
  const PAUSE = 2000;

  const token = $page.params.token;
  const returned = $page.url.searchParams.has('done');
  let invoice: PayPage | null = $state(null);
  let error = $state('');
  let paying = $state(false);
  let checking = $state(false);
  let gone = false;

  const money = (amount: number) => new Intl.NumberFormat(locale, { style: 'currency', currency: invoice!.currency }).format(amount);

  async function load() {
    try {
      invoice = await getPayPage(token);
      if (!returned && invoice.state !== 'processing') return;
      checking = true;
      invoice = await refreshPayPage(token);
      for (let i = 1; i < CHECKS && !gone && invoice.state === 'open'; i++) {
        await new Promise((resolve) => setTimeout(resolve, PAUSE));
        invoice = await refreshPayPage(token);
      }
    } catch (err) {
      // What is already shown stays right if only a check failed
      if (!invoice) error = errorMessage(err);
    } finally {
      checking = false;
    }
  }

  async function pay() {
    paying = true;
    error = '';
    try {
      window.location.assign((await openPayCheckout(token)).url);
    } catch (err) {
      error = errorMessage(err);
      paying = false;
      invoice = await getPayPage(token).catch(() => invoice);
    }
  }

  async function download() {
    try {
      saveFile(`${invoice?.invoiceNumber}.pdf`, await getPayPdf(token));
    } catch (err) {
      error = errorMessage(err, t('Failed to download the PDF'));
    }
  }

  /** The browser's back button on Stripe's page brings this page back as it was left. */
  const shown = (event: PageTransitionEvent) => {
    if (event.persisted) paying = false;
  };

  onMount(() => void load());
  onDestroy(() => (gone = true));
</script>

<svelte:head>
  <title>{invoice ? t('Invoice {0}', invoice.invoiceNumber) : t('Pay an invoice')}</title>
  <meta name="robots" content="noindex" />
  <meta name="referrer" content="no-referrer" />
</svelte:head>
<svelte:window onpageshow={shown} />

<main class="flex min-h-screen flex-col items-center justify-center gap-6 bg-gray-50 px-4 py-12 dark:bg-gray-900">
  <div class="w-full max-w-md rounded-2xl border border-gray-200 bg-white p-8 shadow-xl dark:border-gray-700 dark:bg-gray-800">
    {#if invoice}
      <p class="text-sm text-gray-500 dark:text-gray-400">{invoice.seller}</p>
      <h1 class="text-xl font-bold text-gray-900 dark:text-white">{t('Invoice {0}', invoice.invoiceNumber)}</h1>
      {#if invoice.state === 'open' || invoice.state === 'processing'}
        <p class="mt-6 text-sm text-gray-500 dark:text-gray-400">{t('Amount due')}</p>
        <p class="text-4xl font-bold text-gray-900 dark:text-white" data-testid="amount-due">{money(invoice.amountDue)}</p>
        {#if invoice.amountDue !== invoice.total}<p class="mt-1 text-sm text-gray-500 dark:text-gray-400">{t('of {0} in total', money(invoice.total))}</p>{/if}
        {#if invoice.dueDate}<p class="mt-1 text-sm text-gray-500 dark:text-gray-400">{t('Due: {0}', new Date(invoice.dueDate).toLocaleDateString(locale, { dateStyle: 'long' }))}</p>{/if}
      {/if}
      <div class="mt-6 space-y-3" aria-live="polite">
        {#if error}<Alert variant="error">{error}</Alert>{/if}
        {#if invoice.state === 'paid'}
          <Alert variant="success">{t('This invoice is paid. Thank you!')}</Alert>
        {:else if invoice.state === 'processing'}
          <Alert variant="info">{t('Your payment is on its way. Bank payments can take a few days. You do not need to do anything else.')}</Alert>
        {:else if invoice.state === 'closed'}
          <Alert variant="info">{t('This invoice does not need to be paid.')}</Alert>
        {:else if checking}
          <p class="flex items-center gap-2 text-sm text-gray-600 dark:text-gray-400"><Spinner size="sm" /> {t('Checking your payment…')}</p>
        {:else}
          {#if returned}<Alert variant="info">{t('The payment is not confirmed yet. If you have paid, open this page again in a few minutes.')}</Alert>{/if}
          <Button fullWidth size="lg" loading={paying} on:click={pay}>{t('Pay {0}', money(invoice.amountDue))}</Button>
          <p class="text-center text-xs text-gray-500 dark:text-gray-400">{t('You pay on a secure page of Stripe.')}</p>
        {/if}
        <Button fullWidth variant="secondary" on:click={download}>{t('Download the invoice (PDF)')}</Button>
      </div>
    {:else if error}
      <h1 class="mb-3 text-xl font-bold text-gray-900 dark:text-white">{t('Pay an invoice')}</h1>
      <Alert variant="error">{error}</Alert>
    {:else}
      <div class="flex justify-center py-8"><Spinner size="lg" /></div>
    {/if}
  </div>
  <LanguageSwitch />
</main>
