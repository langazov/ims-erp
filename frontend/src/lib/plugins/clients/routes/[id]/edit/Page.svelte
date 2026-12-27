<script lang="ts">
  import { can } from '$lib/shared/stores/permissions';
  import { t } from '$lib/i18n';
  import { onMount } from 'svelte';
  import { page } from '$lib/router';
  import { goto } from '$lib/router';
  import Button from '$lib/shared/components/forms/Button.svelte';
  import Input from '$lib/shared/components/forms/Input.svelte';
  import Select from '$lib/shared/components/forms/Select.svelte';
  import Card from '$lib/shared/components/layout/Card.svelte';
  import Spinner from '$lib/shared/components/display/Spinner.svelte';
  import Alert from '$lib/shared/components/display/Alert.svelte';
  import { clientsStore } from '../../../stores';
  import type { Client, Address, UpdateClientRequest, ClientStatus } from '$lib/shared/api/clients';

  const clientId = $page.params.id;
  
  let client: Client | null = null;
  let loading = true;
  let saving = false;
  let error: string | null = null;
  let errors: Record<string, string> = {};

  // Form fields
  let name = '';
  let email = '';
  let phone = '';
  let vatNumber = '';
  let registrationNumber = '';
  let electronicAddress = '';
  let status: ClientStatus = 'active';
  let creditLimit = '';
  
  // Billing address
  let billingStreet = '';
  let billingCity = '';
  let billingState = '';
  let billingPostalCode = '';
  let billingCountry = '';

  const statusOptions = [
    { value: 'active', label: t('Active') },
    { value: 'inactive', label: t('Inactive') },
    { value: 'suspended', label: t('Suspended') },
    { value: 'merged', label: t('Merged') }
  ];

  onMount(async () => {
    try {
      client = await clientsStore.loadClient(clientId);
      populateForm(client);
    } catch (err) {
      error = err instanceof Error ? err.message : t('Failed to load client');
    } finally {
      loading = false;
    }
  });

  function populateForm(clientData: Client) {
    name = clientData.name;
    email = clientData.email;
    phone = clientData.phone || '';
    vatNumber = clientData.vatNumber || '';
    registrationNumber = clientData.registrationNumber || '';
    electronicAddress = clientData.electronicAddress || '';
    status = clientData.status;
    creditLimit = String(clientData.creditLimit ?? '');
    
    if (clientData.billingAddress) {
      billingStreet = clientData.billingAddress.street || '';
      billingCity = clientData.billingAddress.city || '';
      billingState = clientData.billingAddress.state || '';
      billingPostalCode = clientData.billingAddress.postalCode || '';
      billingCountry = clientData.billingAddress.country || '';
    }
  }

  function validateForm(): boolean {
    errors = {};

    if (!name.trim()) {
      errors.name = t('Name is required');
    }
    
    if (!email.trim()) {
      errors.email = t('Email is required');
    } else if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email)) {
      errors.email = t('Invalid email format');
    }

    return Object.keys(errors).length === 0;
  }

  async function handleSubmit() {
    if (!validateForm()) return;

    const billingAddress: Address | undefined = billingStreet || billingCity || billingState || billingPostalCode || billingCountry
      ? {
          street: billingStreet,
          city: billingCity,
          state: billingState,
          postalCode: billingPostalCode,
          country: billingCountry
        }
      : undefined;

    const data: UpdateClientRequest = {
      name,
      email,
      phone: phone || undefined,
      vatNumber,
      registrationNumber,
      electronicAddress,
      status,
      creditLimit: parseFloat(creditLimit) || 0,
      billingAddress
    };

    saving = true;
    try {
      await clientsStore.updateClient(clientId, data);
      goto(`/clients/${clientId}`);
    } catch (err) {
      error = err instanceof Error ? err.message : t('Failed to update client');
    } finally {
      saving = false;
    }
  }

  function handleCancel() {
    goto(`/clients/${clientId}`);
  }
</script>

<svelte:head>
  <title>{t('Edit Client')} | ERP System</title>
</svelte:head>

<div class="page-container">
  <div class="page-header">
    <div class="header-content">
      <h1 class="page-title">{t('Edit Client')}</h1>
      <p class="page-description">{t('Update client information and settings')}</p>
    </div>
  </div>

  {#if error}
    <Alert variant="error" dismissible on:dismiss={() => error = null} class="mb-4">
      {error}
    </Alert>
  {/if}

  {#if loading}
    <div class="loading-container">
      <Spinner size="lg" />
      <p>{t('Loading client...')}</p>
    </div>
  {:else if client}
    <Card>
      <form on:submit|preventDefault={handleSubmit}>
        <div class="form-section">
          <h2 class="section-title">{t('Basic Information')}</h2>
          <div class="form-grid">
            <div class="form-item full-width">
              <Input
                id="name"
                label={t('Name')}
                type="text"
                placeholder={t('Enter client name')}
                bind:value={name}
                required
                error={errors.name}
              />
            </div>
            <div class="form-item">
              <Input
                id="email"
                label={t('Email')}
                type="email"
                placeholder={t('Enter email address')}
                bind:value={email}
                required
                error={errors.email}
              />
            </div>
            <div class="form-item">
              <Input
                id="phone"
                label={t('Phone')}
                type="tel"
                placeholder={t('Enter phone number')}
                bind:value={phone}
              />
            </div>
            <div class="form-item">
              <Select
                id="status"
                label={t('Status')}
                options={statusOptions}
                bind:value={status}
                required
              />
            </div>
            <div class="form-item">
              <Input
                id="creditLimit"
              disabled={!$can('client:credit')}
                label={t('Credit Limit')}
                type="number"
                placeholder={t('Enter credit limit')}
                bind:value={creditLimit}
                min="0"
                step="0.01"
              />
            </div>
            <div class="form-item">
              <Input id="vatNumber" label={t('VAT Number')} placeholder={t('BG123456789')} bind:value={vatNumber} helpText={t('With its country code')} />
            </div>
            <div class="form-item">
              <Input id="registrationNumber" label={t('Registration Number')} bind:value={registrationNumber} />
            </div>
            <div class="form-item">
              <Input id="electronicAddress" label={t('Peppol Address')} placeholder={t('9926:BG123456789')} bind:value={electronicAddress} helpText={t('Only if the client is registered')} />
            </div>
          </div>
        </div>

        <div class="form-section">
          <h2 class="section-title">{t('Billing Address')}</h2>
          <div class="form-grid">
            <div class="form-item full-width">
              <Input
                id="billingStreet"
                label={t('Street')}
                type="text"
                placeholder={t('Enter street address')}
                bind:value={billingStreet}
              />
            </div>
            <div class="form-item">
              <Input
                id="billingCity"
                label={t('City')}
                type="text"
                placeholder={t('Enter city')}
                bind:value={billingCity}
              />
            </div>
            <div class="form-item">
              <Input
                id="billingState"
                label={t('State/Province')}
                type="text"
                placeholder={t('Enter state')}
                bind:value={billingState}
              />
            </div>
            <div class="form-item">
              <Input
                id="billingPostalCode"
                label={t('Postal Code')}
                type="text"
                placeholder={t('Enter postal code')}
                bind:value={billingPostalCode}
              />
            </div>
            <div class="form-item">
              <Input
                id="billingCountry"
                label={t('Country')}
                type="text"
                placeholder={t('Enter country')}
                helpText={t('A two-letter code, e.g. BG')}
              bind:value={billingCountry}
              />
            </div>
          </div>
        </div>

        <div class="form-actions">
          <Button variant="secondary" on:click={handleCancel} disabled={saving}>
            {t('Cancel')}
          </Button>
          <Button variant="primary" type="submit" loading={saving}>
            {saving ? t('Saving...') : t('Save Changes')}
          </Button>
        </div>
      </form>
    </Card>
  {:else}
    <Alert variant="error">{t('Client not found')}</Alert>
  {/if}
</div>

<style>
  .page-container {
    padding: 1.5rem;
    max-width: 900px;
    margin: 0 auto;
  }

  .page-header {
    margin-bottom: 1.5rem;
  }

  .page-title {
    font-size: 1.875rem;
    font-weight: 700;
    color: var(--color-gray-900);
    margin: 0;
  }

  .page-description {
    color: var(--color-gray-500);
    margin-top: 0.25rem;
  }

  .loading-container {
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    padding: 3rem;
    gap: 1rem;
    color: var(--color-gray-500);
  }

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
