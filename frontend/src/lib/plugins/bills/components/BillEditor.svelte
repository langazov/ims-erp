<script lang="ts">
  import { t } from '$lib/i18n';
  import { onMount, untrack } from 'svelte';
  import Alert from '$lib/shared/components/display/Alert.svelte';
  import Button from '$lib/shared/components/forms/Button.svelte';
  import Input from '$lib/shared/components/forms/Input.svelte';
  import Select from '$lib/shared/components/forms/Select.svelte';
  import Textarea from '$lib/shared/components/forms/Textarea.svelte';
  import Card from '$lib/shared/components/layout/Card.svelte';
  import { errorMessage } from '$lib/shared/api';
  import { createBill, getSuppliers, updateBill, type Bill, type Supplier } from '$lib/shared/api/bills';
  import { loadAll } from '$lib/shared/utils/files';
  import ProjectPicker from '$lib/plugins/time/components/ProjectPicker.svelte';
  import { currencyOptions, vatCategoryOptions } from '$lib/plugins/invoices/form';
  import { billForm, billProblem, emptyBill, newRow, toBillInput, totalOf, vatOf, type VatRow } from '../form';
  import { money, today } from '../display';

  let { bill, supplierId = '', projectId = '', onsaved, oncancel }: { bill?: Bill; supplierId?: string; projectId?: string; onsaved: (saved: Bill) => void; oncancel: () => void } = $props();

  let form = $state(untrack(() => (bill ? billForm(bill) : emptyBill(today(), supplierId))));
  let project = $state(untrack(() => projectId));
  let suppliers: Supplier[] = $state([]);
  let error = $state('');
  let saving = $state(false);
  const total = $derived(totalOf(form.rows));
  const cell = 'w-full rounded-lg border border-gray-300 bg-white px-3 py-2 text-sm text-gray-900 focus:outline-none focus:ring-2 focus:ring-primary-500 dark:border-gray-600 dark:bg-gray-800 dark:text-gray-100';
  const types = [{ value: 'standard', label: t('Invoice') }, { value: 'credit_note', label: t('Credit note') }];

  onMount(async () => {
    try {
      suppliers = await loadAll((page, pageSize) => getSuppliers({ page, pageSize, sortBy: 'name', sortOrder: 'asc' }));
      if (!bill && form.supplierId) useAccount();
    } catch (err) {
      error = errorMessage(err, t('The suppliers could not be loaded'));
    }
  });

  function useAccount() {
    form.iban = suppliers.find((supplier) => supplier.id === form.supplierId)?.iban ?? '';
  }

  function recalculate(row: VatRow) {
    row.tax = vatOf(row);
  }

  async function save(event: Event) {
    event.preventDefault();
    error = billProblem(form);
    if (error) return;
    saving = true;
    try {
      const input = toBillInput($state.snapshot(form));
      onsaved(await (bill ? updateBill(bill.id, input) : createBill({ ...input, projectId: project || undefined })));
    } catch (err) {
      error = errorMessage(err, t('The bill could not be saved'));
    } finally {
      saving = false;
    }
  }
</script>

<form class="flex flex-col gap-6" onsubmit={save}>
  {#if error}<Alert variant="error">{error}</Alert>{/if}
  <Card>
    <div class="grid grid-cols-1 gap-4 sm:grid-cols-2">
      <Select id="supplier" label={t('Supplier')} required options={suppliers.map((supplier) => ({ value: supplier.id, label: supplier.name }))} bind:value={form.supplierId} placeholder={suppliers.length ? t('Select a supplier') : t('Add a supplier first')} on:change={useAccount} />
      <Select id="billType" label={t('Type')} options={types} bind:value={form.type} />
      <Input id="billNumber" label={t('Number')} bind:value={form.number} required helpText={t('As printed on the document')} />
      <Select id="billCurrency" label={t('Currency')} options={currencyOptions} bind:value={form.currency} />
      <Input id="billIssueDate" label={t('Issue date')} type="date" bind:value={form.issueDate} required />
      <Input id="billDueDate" label={t('Due date')} type="date" bind:value={form.dueDate} />
      <Input id="billSupplyDate" label={t('Supply date')} type="date" bind:value={form.supplyDate} helpText={t('Only if it is not the issue date')} />
      <Input id="billIban" label={t('Pay to IBAN')} bind:value={form.iban} />
      <Input id="billReference" label={t('Payment reference')} bind:value={form.paymentReference} />
      <Input id="billOrder" label={t('Purchase order')} bind:value={form.purchaseOrder} />
      {#if !bill}<ProjectPicker id="billProject" bind:value={project} helpText={t('The project that this cost is for')} />{/if}
    </div>
  </Card>
  <Card>
    <div class="mb-3 flex items-center justify-between">
      <h2 class="text-lg font-semibold text-gray-900 dark:text-white">{t('Amounts per VAT rate')}</h2>
      <Button size="sm" variant="secondary" on:click={() => form.rows.push(newRow())}>{t('+ Add Rate')}</Button>
    </div>
    <div class="flex flex-col gap-3">
      {#each form.rows as row (row.id)}
        <div class="grid items-end gap-3 text-xs text-gray-500 dark:text-gray-400 sm:grid-cols-[6rem_1fr_1fr_1.5fr_2rem]">
          <label>{t('VAT %')}<input class={cell} type="number" min="0" max="100" step="any" bind:value={row.rate} oninput={() => recalculate(row)} /></label>
          <label>{t('Net amount')}<input class={cell} type="number" min="0" step="0.01" bind:value={row.taxable} oninput={() => recalculate(row)} /></label>
          <label>{t('VAT')}<input class={cell} type="number" min="0" step="0.01" bind:value={row.tax} /></label>
          {#if !row.rate}
            <label>{t('Why no VAT?')}
              <select class={cell} bind:value={row.category}>
                <option value="">{t('Choose a reason')}</option>
                {#each vatCategoryOptions as option (option.value)}<option value={option.value}>{option.label}</option>{/each}
              </select>
            </label>
          {:else}<span></span>{/if}
          <button type="button" class="pb-2 text-lg text-gray-400 hover:text-red-600 disabled:opacity-30" aria-label={t('Remove this rate')} disabled={form.rows.length === 1} onclick={() => (form.rows = form.rows.filter((other) => other.id !== row.id))}>×</button>
        </div>
      {/each}
    </div>
    <p class="mt-4 text-right text-lg font-semibold text-gray-900 dark:text-white">{t('Total {0}', money(total, form.currency))}</p>
  </Card>
  <Card><Textarea id="billNotes" label={t('Notes')} bind:value={form.notes} /></Card>
  <div class="flex justify-end gap-3">
    <Button variant="secondary" on:click={oncancel}>{t('Cancel')}</Button>
    <Button type="submit" loading={saving}>{t('Save Bill')}</Button>
  </div>
</form>
