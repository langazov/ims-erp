<script lang="ts">
  import { t } from '$lib/i18n';
  import { untrack } from 'svelte';
  import Alert from '$lib/shared/components/display/Alert.svelte';
  import Button from '$lib/shared/components/forms/Button.svelte';
  import Input from '$lib/shared/components/forms/Input.svelte';
  import { errorMessage } from '$lib/shared/api';
  import { createCreditNote, type Invoice } from '$lib/shared/api/invoices';

  let { invoice, onsaved, oncancel }: { invoice: Invoice; onsaved: (note: Invoice) => void; oncancel: () => void } = $props();

  const lines = untrack(() => invoice.items.map((item) => ({ id: item.id, description: item.description, left: Number((item.quantity - item.creditedQuantity).toFixed(6)) })).filter((line) => line.left > 0));
  let quantities: (number | null)[] = $state(lines.map((line) => line.left));
  let reason = $state('');
  let error = $state('');
  let saving = $state(false);

  async function save(event: Event) {
    event.preventDefault();
    const items = lines.map((line, n) => ({ lineId: line.id, quantity: quantities[n] ?? 0 })).filter((item) => item.quantity > 0);
    error = !reason.trim() ? t('Enter a reason') : !items.length ? t('Enter a quantity to credit') : '';
    if (error) return;
    saving = true;
    try {
      onsaved(await createCreditNote(invoice.id, { reason, items }));
    } catch (err) {
      error = errorMessage(err, t('The credit note could not be created'));
    } finally {
      saving = false;
    }
  }
</script>

<form class="space-y-4" onsubmit={save}>
  <p class="text-sm text-gray-600 dark:text-gray-400">{t('An invoice that was sent cannot be changed. A credit note takes back all or part of it.')}</p>
  {#if error}<Alert variant="error">{error}</Alert>{/if}
  <Input id="creditReason" label={t('Reason')} bind:value={reason} required />
  {#each lines as line, n (line.id)}
    <label class="flex items-center justify-between gap-4 text-sm text-gray-700 dark:text-gray-300">
      <span>{line.description} <span class="text-gray-500">{t('(up to {0})', line.left)}</span></span>
      <input class="w-28 rounded-lg border border-gray-300 bg-white px-3 py-2 text-right focus:outline-none focus:ring-2 focus:ring-primary-500 dark:border-gray-600 dark:bg-gray-800" type="number" min="0" max={line.left} step="any" bind:value={quantities[n]} />
    </label>
  {/each}
  <div class="flex justify-end gap-3">
    <Button variant="secondary" on:click={oncancel}>{t('Cancel')}</Button>
    <Button type="submit" loading={saving}>{t('Create Credit Note')}</Button>
  </div>
</form>
