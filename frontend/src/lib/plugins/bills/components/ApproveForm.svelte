<script lang="ts">
  import { server, t } from '$lib/i18n';
  import { onMount, untrack } from 'svelte';
  import Alert from '$lib/shared/components/display/Alert.svelte';
  import Button from '$lib/shared/components/forms/Button.svelte';
  import Input from '$lib/shared/components/forms/Input.svelte';
  import Select from '$lib/shared/components/forms/Select.svelte';
  import { errorMessage } from '$lib/shared/api';
  import { approveBill, getVatLedger, type Bill, type VatCredit } from '$lib/shared/api/bills';
  import { suggestedPeriod } from '../form';
  import { today } from '../display';

  let { bill, onsaved, oncancel }: { bill: Bill; onsaved: (saved: Bill) => void; oncancel: () => void } = $props();

  let vatPeriod = $state(untrack(() => suggestedPeriod(bill.issueDate, today())));
  let vatCredit: VatCredit = $state('full');
  let exchangeRate: number | string = $state('');
  let currency = $state('');
  let confirmed = $state(false);
  let error = $state('');
  let saving = $state(false);
  const credits = [
    { value: 'full', label: t('All of it') },
    { value: 'partial', label: t('Part of it') },
    { value: 'none', label: t('None') }
  ];

  onMount(async () => {
    try {
      currency = (await getVatLedger(vatPeriod)).currency;
    } catch (err) {
      error = errorMessage(err);
    }
  });

  async function save(event: Event) {
    event.preventDefault();
    error = bill.warnings.length && !confirmed ? t('Check the warnings and confirm them') : '';
    if (error) return;
    saving = true;
    try {
      onsaved(await approveBill(bill.id, { vatPeriod, vatCredit, exchangeRate: Number(exchangeRate) || 0, confirm: confirmed }));
    } catch (err) {
      error = errorMessage(err, t('The bill could not be approved'));
    } finally {
      saving = false;
    }
  }
</script>

<form class="space-y-4" onsubmit={save}>
  {#if error}<Alert variant="error">{error}</Alert>{/if}
  <label class="block text-sm font-medium text-gray-700 dark:text-gray-300">
    {t('Month in the purchase ledger')}
    <input id="vatPeriod" class="mt-1 w-full rounded-lg border border-gray-300 bg-white px-4 py-2 dark:border-gray-600 dark:bg-gray-800" type="month" required bind:value={vatPeriod} />
  </label>
  <Select id="vatCredit" label={t('VAT you can deduct')} options={credits} bind:value={vatCredit} />
  {#if currency && currency !== bill.currency}
    <Input id="billExchangeRate" label={t('Exchange rate')} type="number" min="0" step="any" required bind:value={exchangeRate} helpText={t('{0} for 1 {1}', currency, bill.currency)} />
  {/if}
  {#if bill.warnings.length}
    <Alert variant="warning"><ul class="list-disc space-y-1 pl-4">{#each bill.warnings as warning (warning)}<li>{server(warning)}</li>{/each}</ul></Alert>
    <label class="flex items-center gap-2 text-sm text-gray-700 dark:text-gray-300"><input id="confirmWarnings" type="checkbox" bind:checked={confirmed} /> {t('I checked this and the bill is correct')}</label>
  {/if}
  <div class="flex justify-end gap-3">
    <Button variant="secondary" on:click={oncancel}>{t('Cancel')}</Button>
    <Button type="submit" loading={saving}>{t('Approve Bill')}</Button>
  </div>
</form>
