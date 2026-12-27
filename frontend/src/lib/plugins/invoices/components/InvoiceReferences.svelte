<script lang="ts">
  import { t } from '$lib/i18n';
  import Input from '$lib/shared/components/forms/Input.svelte';
  import type { InvoiceReferences } from '../form';

  let { value = $bindable(), currency, vatCurrency, disabled = false }: { value: InvoiceReferences; currency: string; vatCurrency: string; disabled?: boolean } = $props();
</script>

<Input id="supplyDate" label={t('Supply Date')} type="date" bind:value={value.supplyDate} {disabled} helpText={t('Only if it is not the issue date')} />
<Input id="purchaseOrder" label={t('Purchase Order')} bind:value={value.purchaseOrder} {disabled} helpText={t('The client\'s order number')} />
<Input id="buyerReference" label={t('Buyer Reference')} bind:value={value.buyerReference} {disabled} helpText={t('Public bodies usually require one')} />
{#if vatCurrency && currency !== vatCurrency}
  <Input id="exchangeRate" label={t('Exchange Rate')} type="number" min="0" step="any" bind:value={value.exchangeRate} {disabled} helpText={t('{0} for 1 {1}, as VAT must also be stated in {2}', vatCurrency, currency, vatCurrency)} />
{/if}
