<script lang="ts">
  import { t } from '$lib/i18n';
  import { untrack } from 'svelte';
  import Alert from '$lib/shared/components/display/Alert.svelte';
  import Button from '$lib/shared/components/forms/Button.svelte';
  import Input from '$lib/shared/components/forms/Input.svelte';
  import { errorMessage } from '$lib/shared/api';
  import { createSupplier, updateSupplier, type Supplier } from '$lib/shared/api/bills';
  import { canApprove, canEdit } from '$lib/plugins/bills/display';

  let { supplier, onsaved }: { supplier?: Supplier; onsaved: (saved: Supplier) => void } = $props();

  const blank = { name: '', vatNumber: '', registrationNumber: '', electronicAddress: '', email: '', phone: '', iban: '', bic: '', address: { street: '', city: '', state: '', postalCode: '', country: '' } };
  let form = $state(untrack(() => structuredClone(supplier ? { ...blank, ...$state.snapshot(supplier) } : blank)));
  let error = $state('');
  let saving = $state(false);

  async function save(event: Event) {
    event.preventDefault();
    error = '';
    saving = true;
    const { iban, bic, ...rest } = $state.snapshot(form);
    const data = $canApprove ? { ...rest, iban, bic } : rest;
    try {
      onsaved(await (supplier ? updateSupplier(supplier.id, data) : createSupplier(data)));
    } catch (err) {
      error = errorMessage(err, t('The supplier could not be saved'));
    } finally {
      saving = false;
    }
  }
</script>

<form class="grid grid-cols-1 gap-4 sm:grid-cols-2" onsubmit={save}>
  {#if error}<div class="sm:col-span-2"><Alert variant="error">{error}</Alert></div>{/if}
  <div class="sm:col-span-2"><Input id="supplierName" label={t('Name')} bind:value={form.name} required disabled={!$canEdit} /></div>
  <Input id="supplierVat" label={t('VAT number')} bind:value={form.vatNumber} disabled={!$canEdit} helpText={t('With its country code, e.g. BG123456789')} />
  <Input id="supplierRegistration" label={t('Registration number')} bind:value={form.registrationNumber} disabled={!$canEdit} />
  <div class="sm:col-span-2"><Input id="supplierStreet" label={t('Street')} bind:value={form.address.street} disabled={!$canEdit} /></div>
  <Input id="supplierCity" label={t('City')} bind:value={form.address.city} disabled={!$canEdit} />
  <Input id="supplierPostalCode" label={t('Postal code')} bind:value={form.address.postalCode} disabled={!$canEdit} />
  <Input id="supplierCountry" label={t('Country')} bind:value={form.address.country} disabled={!$canEdit} helpText={t('A two-letter code, e.g. BG')} />
  <Input id="supplierAddress" label={t('Peppol address')} bind:value={form.electronicAddress} disabled={!$canEdit} />
  <Input id="supplierEmail" label={t('Email')} type="email" bind:value={form.email} disabled={!$canEdit} />
  <Input id="supplierPhone" label={t('Phone')} type="tel" bind:value={form.phone} disabled={!$canEdit} />
  <Input id="supplierIban" label={t('IBAN')} bind:value={form.iban} disabled={!$canEdit || !$canApprove} helpText={$canApprove ? t('Confirm it with the supplier. Bills with another account raise a warning.') : t('Only someone who may approve bills can change it')} />
  <Input id="supplierBic" label={t('BIC')} bind:value={form.bic} disabled={!$canEdit || !$canApprove} />
  {#if $canEdit}<div class="sm:col-span-2"><Button type="submit" loading={saving}>{t('Save Supplier')}</Button></div>{/if}
</form>
