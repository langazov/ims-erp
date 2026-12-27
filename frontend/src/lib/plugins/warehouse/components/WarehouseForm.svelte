<script lang="ts">
  import { t } from '$lib/i18n';
  import { createEventDispatcher } from 'svelte';
  import Button from '$lib/shared/components/forms/Button.svelte';
  import Input from '$lib/shared/components/forms/Input.svelte';
  import Select from '$lib/shared/components/forms/Select.svelte';
  import Card from '$lib/shared/components/layout/Card.svelte';
  import Alert from '$lib/shared/components/display/Alert.svelte';
  import { errorMessage } from '$lib/shared/api';
  import { createWarehouse, updateWarehouse, type Warehouse, type WarehouseStatus, type WarehouseType } from '$lib/shared/api/warehouse';

  /** The warehouse to edit. Without it the form makes a new one. */
  export let warehouse: Warehouse | null = null;

  const dispatch = createEventDispatcher<{ saved: Warehouse; cancel: void }>();

  let code = warehouse?.code ?? '';
  let name = warehouse?.name ?? '';
  let type: WarehouseType = warehouse?.type ?? 'main';
  let status: WarehouseStatus = warehouse?.status ?? 'active';
  let capacity = String(warehouse?.capacity || '');
  let { street = '', city = '', state = '', postalCode = '', country = '' } = warehouse?.address ?? {};

  let errors: Record<string, string> = {};
  let submitting = false;
  let error: string | null = null;

  const typeOptions = [
    { value: 'main', label: t('Main') },
    { value: 'distribution', label: t('Distribution') },
    { value: 'retail', label: t('Retail') },
    { value: 'virtual', label: t('Virtual') }
  ];
  const statusOptions = [
    { value: 'active', label: t('Active') },
    { value: 'inactive', label: t('Inactive') }
  ];

  function validateForm(): boolean {
    errors = {};
    if (!code.trim()) errors.code = t('Warehouse code is required');
    else if (!/^[A-Z0-9-]+$/i.test(code.trim())) errors.code = t('Code must contain only letters, numbers, and hyphens');
    if (!name.trim()) errors.name = t('Name is required');
    const units = Number(capacity || 0);
    if (!Number.isInteger(units) || units < 0) errors.capacity = t('Capacity must be a whole number');
    return Object.keys(errors).length === 0;
  }

  async function handleSubmit() {
    if (!validateForm()) return;
    const data = {
      code: code.trim().toUpperCase(),
      name: name.trim(),
      type,
      capacity: Number(capacity || 0),
      address: { street, city, state, postalCode, country }
    };
    submitting = true;
    error = null;
    try {
      dispatch('saved', warehouse ? await updateWarehouse(warehouse.id, { ...data, status }) : await createWarehouse(data));
    } catch (err) {
      error = errorMessage(err, t('Failed to save the warehouse'));
    } finally {
      submitting = false;
    }
  }
</script>

{#if error}
  <Alert variant="error" dismissible on:dismiss={() => (error = null)} class="mb-4">
    {error}
  </Alert>
{/if}

<Card>
  <form on:submit|preventDefault={handleSubmit}>
    <div class="form-section">
      <h2 class="section-title">{t('Warehouse Information')}</h2>
      <div class="form-grid">
        <div class="form-item">
          <Input
            id="code"
            label={t('Warehouse Code')}
            type="text"
            placeholder={t('e.g., WH001')}
            bind:value={code}
            required
            error={errors.code}
            helpText={t('Unique identifier for the warehouse')}
          />
        </div>
        <div class="form-item">
          <Input
            id="name"
            label={t('Warehouse Name')}
            type="text"
            placeholder={t('Enter warehouse name')}
            bind:value={name}
            required
            error={errors.name}
          />
        </div>
        <div class="form-item">
          <Select
            id="type"
            label={t('Warehouse Type')}
            options={typeOptions}
            bind:value={type}
            required
          />
        </div>
        {#if warehouse}
          <div class="form-item">
            <Select id="status" label={t('Status')} options={statusOptions} bind:value={status} required />
          </div>
        {/if}
        <div class="form-item">
          <Input
            id="capacity"
            label={t('Capacity (units)')}
            type="number"
            placeholder={t('Enter capacity')}
            bind:value={capacity}
            min="0"
            step="1"
            helpText={t('0 means no limit')}
            error={errors.capacity}
          />
        </div>
      </div>
    </div>

    <div class="form-section">
      <h2 class="section-title">{t('Address')}</h2>
      <div class="form-grid">
        <div class="form-item full-width">
          <Input
            id="street"
            label={t('Street')}
            type="text"
            placeholder={t('Enter street address')}
            bind:value={street}
          />
        </div>
        <div class="form-item">
          <Input
            id="city"
            label={t('City')}
            type="text"
            placeholder={t('Enter city')}
            bind:value={city}
          />
        </div>
        <div class="form-item">
          <Input
            id="state"
            label={t('State/Province')}
            type="text"
            placeholder={t('Enter state')}
            bind:value={state}
          />
        </div>
        <div class="form-item">
          <Input
            id="postalCode"
            label={t('Postal Code')}
            type="text"
            placeholder={t('Enter postal code')}
            bind:value={postalCode}
          />
        </div>
        <div class="form-item">
          <Input
            id="country"
            label={t('Country')}
            type="text"
            placeholder={t('Enter country')}
            bind:value={country}
          />
        </div>
      </div>
    </div>

    <div class="form-actions">
      <Button variant="secondary" on:click={() => dispatch('cancel')} disabled={submitting}>
        {t('Cancel')}
      </Button>
      <Button variant="primary" type="submit" loading={submitting}>
        {warehouse ? t('Save Changes') : t('Create Warehouse')}
      </Button>
    </div>
  </form>
</Card>

<style>
  .form-section {
    margin-bottom: 2rem;
  }

  .section-title {
    font-size: 1.125rem;
    font-weight: 600;
    color: var(--color-gray-900);
    margin-bottom: 1rem;
    padding-bottom: 0.5rem;
    border-bottom: 1px solid var(--color-gray-200);
  }

  .form-grid {
    display: grid;
    grid-template-columns: repeat(2, 1fr);
    gap: 1rem;
  }

  .form-item {
    min-width: 0;
  }

  .form-item.full-width {
    grid-column: 1 / -1;
  }

  .form-actions {
    display: flex;
    justify-content: flex-end;
    gap: 0.75rem;
    padding-top: 1.5rem;
    border-top: 1px solid var(--color-gray-200);
    margin-top: 2rem;
  }

  @media (max-width: 640px) {
    .form-grid {
      grid-template-columns: 1fr;
    }

    .form-item.full-width {
      grid-column: 1;
    }
  }
</style>
