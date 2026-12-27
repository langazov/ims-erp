<script lang="ts">
  import { t } from '$lib/i18n';
  import { goto } from '$lib/router';
  import Button from '$lib/shared/components/forms/Button.svelte';
  import Input from '$lib/shared/components/forms/Input.svelte';
  import Textarea from '$lib/shared/components/forms/Textarea.svelte';
  import Card from '$lib/shared/components/layout/Card.svelte';
  import Alert from '$lib/shared/components/display/Alert.svelte';
  import StockItemPicker from '$lib/plugins/inventory/components/StockItemPicker.svelte';
  import { errorMessage } from '$lib/shared/api';
  import { createAdjustment, type InventoryItem } from '$lib/shared/api/inventory';
  import { toast } from '$lib/shared/stores/toast';

  let item: InventoryItem | null = null;
  let quantity = '';
  let reason = '';
  let errors: Record<string, string> = {};
  let error: string | null = null;
  let saving = false;

  $: counted = quantity === '' ? NaN : Number(quantity);
  $: difference = item && !isNaN(counted) ? counted - item.quantity : null;

  async function save() {
    errors = {};
    if (!item) errors.item = t('Choose a stock item');
    if (!Number.isInteger(counted) || counted < 0) errors.quantity = t('Enter a whole number, 0 or more');
    else if (difference === 0) errors.quantity = t('This is the quantity already recorded');
    if (!reason.trim()) errors.reason = t('Reason is required');
    if (!item || Object.keys(errors).length > 0) return;
    saving = true;
    error = null;
    try {
      await createAdjustment({ itemId: item.id, adjustedQuantity: counted, reason: reason.trim() });
      toast.success(t('Adjustment requested'));
      goto('/inventory/adjustments');
    } catch (err) {
      error = errorMessage(err, t('Failed to request the adjustment'));
    } finally {
      saving = false;
    }
  }
</script>

<svelte:head>
  <title>{t('New Adjustment')} | ERP System</title>
</svelte:head>

<div class="page-container">
  <h1 class="page-title">{t('New Adjustment')}</h1>
  <p class="page-description">{t('The stock changes once the adjustment is approved')}</p>
  {#if error}
    <Alert variant="error" dismissible on:dismiss={() => (error = null)} class="mb-4">{error}</Alert>
  {/if}
  <Card>
    <form class="form" on:submit|preventDefault={save}>
      <StockItemPicker bind:item error={errors.item} />
      <Input
        id="quantity"
        label={t('Correct quantity')}
        type="number"
        min="0"
        step="1"
        required
        bind:value={quantity}
        error={errors.quantity}
        helpText={item ? t('Recorded: {0}', item.quantity) + (difference ? ` (${difference > 0 ? '+' : ''}${difference})` : '') : ''}
      />
      <Textarea id="reason" label={t('Reason')} required rows={3} bind:value={reason} error={errors.reason} />
      <div class="actions">
        <Button variant="secondary" on:click={() => goto('/inventory/adjustments')}>{t('Cancel')}</Button>
        <Button type="submit" loading={saving}>{t('Request Adjustment')}</Button>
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
