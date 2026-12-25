<script lang="ts">
  import Input from '$lib/shared/components/forms/Input.svelte';
  import type { InvoiceReferences } from '../form';

  let { value = $bindable(), currency, vatCurrency, disabled = false }: { value: InvoiceReferences; currency: string; vatCurrency: string; disabled?: boolean } = $props();
</script>

<Input id="supplyDate" label="Supply Date" type="date" bind:value={value.supplyDate} {disabled} helpText="Only if it is not the issue date" />
<Input id="purchaseOrder" label="Purchase Order" bind:value={value.purchaseOrder} {disabled} helpText="The client's order number" />
<Input id="buyerReference" label="Buyer Reference" bind:value={value.buyerReference} {disabled} helpText="Public bodies usually require one" />
{#if vatCurrency && currency !== vatCurrency}
  <Input id="exchangeRate" label="Exchange Rate" type="number" min="0" step="any" bind:value={value.exchangeRate} {disabled} helpText="{vatCurrency} for 1 {currency}, as VAT must also be stated in {vatCurrency}" />
{/if}
