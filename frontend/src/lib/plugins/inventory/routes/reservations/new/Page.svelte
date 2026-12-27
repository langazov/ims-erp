<script lang="ts">
  import { t } from '$lib/i18n';
  import { goto } from '$lib/router';
  import Button from '$lib/shared/components/forms/Button.svelte';
  import Input from '$lib/shared/components/forms/Input.svelte';
  import Card from '$lib/shared/components/layout/Card.svelte';
  import Alert from '$lib/shared/components/display/Alert.svelte';
  import StockItemPicker from '$lib/plugins/inventory/components/StockItemPicker.svelte';
  import { errorMessage } from '$lib/shared/api';
  import { createReservation, type InventoryItem } from '$lib/shared/api/inventory';
  import { toast } from '$lib/shared/stores/toast';

  let item: InventoryItem | null = null;
  let quantity = '1';
  let reservedFor = '';
  let expiresAt = '';
  let errors: Record<string, string> = {};
  let error: string | null = null;
  let saving = false;

  async function save() {
    errors = {};
    const amount = Number(quantity);
    if (!item) errors.item = t('Choose a stock item');
    if (!Number.isInteger(amount) || amount < 1) errors.quantity = t('Enter a whole number, 1 or more');
    else if (item && amount > item.availableQuantity) errors.quantity = t('Only {0} available', item.availableQuantity);
    if (!reservedFor.trim()) errors.reservedFor = t('Say who or what this is for');
    if (!item || Object.keys(errors).length > 0) return;
    saving = true;
    error = null;
    try {
      await createReservation({ itemId: item.id, quantity: amount, reservedFor: reservedFor.trim(), expiresAt: expiresAt || undefined });
      toast.success(t('Stock reserved'));
      goto('/inventory/reservations');
    } catch (err) {
      error = errorMessage(err, t('Failed to reserve stock'));
    } finally {
      saving = false;
    }
  }
</script>

<svelte:head>
  <title>{t('New Reservation')} | ERP System</title>
</svelte:head>

<div class="page-container">
  <h1 class="page-title">{t('New Reservation')}</h1>
  <p class="page-description">{t('Reserved stock cannot be sold until it is released. Orders reserve their own stock.')}</p>
  {#if error}
    <Alert variant="error" dismissible on:dismiss={() => (error = null)} class="mb-4">{error}</Alert>
  {/if}
  <Card>
    <form class="form" on:submit|preventDefault={save}>
      <StockItemPicker bind:item error={errors.item} />
      <Input id="quantity" label={t('Quantity')} type="number" min="1" step="1" required bind:value={quantity} error={errors.quantity} />
      <Input id="reservedFor" label={t('Reserved for')} placeholder={t('e.g. a customer or a project')} required bind:value={reservedFor} error={errors.reservedFor} />
      <Input id="expiresAt" label={t('Valid through')} type="date" bind:value={expiresAt} helpText={t('Leave empty to keep it until it is released')} />
      <div class="actions">
        <Button variant="secondary" on:click={() => goto('/inventory/reservations')}>{t('Cancel')}</Button>
        <Button type="submit" loading={saving}>{t('Reserve')}</Button>
      </div>
    </form>
  </Card>
</div>

<style>
  .page-container { max-width: 720px; margin: 0 auto; padding: 1.5rem; }
  .page-title { font-size: 1.5rem; font-weight: 700; }
  .page-description { color: #6b7280; margin-bottom: 1.5rem; }
  .form { display: flex; flex-direction: column; gap: 1rem; }
  .actions { display: flex; justify-content: flex-end; gap: 0.75rem; }
</style>
