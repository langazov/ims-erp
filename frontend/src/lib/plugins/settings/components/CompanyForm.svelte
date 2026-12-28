<script lang="ts">
  import { t } from '$lib/i18n';
  import { onMount } from 'svelte';
  import Alert from '$lib/shared/components/display/Alert.svelte';
  import Button from '$lib/shared/components/forms/Button.svelte';
  import Input from '$lib/shared/components/forms/Input.svelte';
  import Select from '$lib/shared/components/forms/Select.svelte';
  import { errorMessage } from '$lib/shared/api';
  import { getCompany, updateCompany, type Company } from '$lib/shared/api/invoices';
  import { toast } from '$lib/shared/stores/toast';

  let { readonly = false }: { readonly?: boolean } = $props();
  let company: Company | null = $state(null);
  let error = $state('');
  let saving = $state(false);

  const numberings = [
    { value: 'yearly', label: t('New series each year, INV-2026-00001') },
    { value: 'continuous', label: t('One 10-digit series, 0000000001') }
  ];

  onMount(async () => {
    try {
      company = await getCompany();
    } catch (err) {
      error = errorMessage(err, t('The company details could not be loaded'));
    }
  });

  async function save(event: Event) {
    event.preventDefault();
    if (!company) return;
    error = '';
    saving = true;
    try {
      company = await updateCompany(company);
      toast.success(t('Company details saved'));
    } catch (err) {
      error = errorMessage(err, t('The company details could not be saved'));
    } finally {
      saving = false;
    }
  }
</script>

<h2 class="mb-1 text-lg font-semibold text-gray-900 dark:text-white">{t('Company details')}</h2>
<p class="mb-4 text-sm text-gray-600 dark:text-gray-400">{t('These appear on your invoices as the seller. Invoices already sent keep the details they were sent with.')}</p>
{#if error}<div class="mb-4"><Alert variant="error">{error}</Alert></div>{/if}
{#if company}
  <form class="grid grid-cols-1 gap-4 sm:grid-cols-2" onsubmit={save}>
    <div class="sm:col-span-2"><Input id="companyName" label={t('Legal name')} bind:value={company.name} required disabled={readonly} /></div>
    <Input id="companyVat" label={t('VAT number')} bind:value={company.vatNumber} disabled={readonly} helpText={t('With its country code, e.g. BG123456789')} />
    <Input id="companyRegistration" label={t('Registration number')} bind:value={company.registrationNumber} disabled={readonly} />
    <div class="sm:col-span-2"><Input id="companyStreet" label={t('Street')} bind:value={company.address.street} required disabled={readonly} /></div>
    <Input id="companyCity" label={t('City')} bind:value={company.address.city} required disabled={readonly} />
    <Input id="companyPostalCode" label={t('Postal code')} bind:value={company.address.postalCode} disabled={readonly} />
    <Input id="companyCountry" label={t('Country')} bind:value={company.address.country} required disabled={readonly} helpText={t('A two-letter code, e.g. BG')} />
    <Input id="companyEmail" label={t('Email')} type="email" bind:value={company.email} disabled={readonly} />
    <Input id="companyPhone" label={t('Phone')} type="tel" bind:value={company.phone} disabled={readonly} />
    <Input id="companyIban" label={t('IBAN')} bind:value={company.iban} disabled={readonly} />
    <Input id="companyBic" label={t('BIC')} bind:value={company.bic} disabled={readonly} />
    <Input id="companyElectronicAddress" label={t('Peppol address')} bind:value={company.electronicAddress} disabled={readonly} helpText={t('Only if you are registered, e.g. 9926:BG123456789')} />
    <div class="sm:col-span-2">
      <Select id="companyNumbering" label={t('Invoice numbers')} options={numberings} bind:value={company.numbering} required disabled={readonly} helpText={t('Some countries, such as Bulgaria, require one 10-digit series')} />
    </div>
    {#if company.onlinePayments}
      <label class="flex items-center gap-2 text-sm text-gray-700 dark:text-gray-300 sm:col-span-2">
        <input type="checkbox" disabled={readonly} checked={!company.paymentLinksOff} onchange={(event) => { if (company) company.paymentLinksOff = !event.currentTarget.checked; }} />
        {t('Add a link for online payment to every invoice')}
      </label>
    {/if}
    {#if !readonly}<div class="sm:col-span-2"><Button type="submit" loading={saving}>{t('Save Company Details')}</Button></div>{/if}
  </form>
{/if}
