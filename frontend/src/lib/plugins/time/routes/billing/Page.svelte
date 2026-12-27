<script lang="ts">
  import Link from '$lib/shared/components/display/Link.svelte';
  import { decimal, t } from '$lib/i18n';
  import { onMount } from 'svelte';
  import { goto, page } from '$lib/router';
  import Alert from '$lib/shared/components/display/Alert.svelte';
  import Button from '$lib/shared/components/forms/Button.svelte';
  import Input from '$lib/shared/components/forms/Input.svelte';
  import Select from '$lib/shared/components/forms/Select.svelte';
  import Card from '$lib/shared/components/layout/Card.svelte';
  import { errorMessage } from '$lib/shared/api';
  import { createTimeInvoice, getUnbilled, previewTimeInvoice, releaseTimeInvoice, type Grouping, type TimeInvoicePreview, type Unbilled } from '$lib/shared/api/time';
  import { toast } from '$lib/shared/stores/toast';
  import { latest } from '$lib/shared/utils/latest';
  import TimeNav from '../../components/TimeNav.svelte';
  import { canManage, duration, money, today } from '../../display';

  const newestList = latest();
  const newestPreview = latest();
  const groupings: { value: Grouping; label: string }[] = [
    { value: 'position', label: t('One line per position') },
    { value: 'person', label: t('One line per person and position') },
    { value: 'entry', label: t('One line per time entry') }
  ];
  let dateFrom = $state('');
  let dateTo = $state(today());
  let groupBy = $state<Grouping>('position');
  let taxRate = $state<string | number>(0);
  let unbilled = $state<Unbilled>({ projects: [], releasable: [] });
  let chosen: string[] = $state([$page.url.searchParams.get('projectId') ?? ''].filter(Boolean));
  let preview = $state<TimeInvoicePreview | null>(null);
  let loading = $state(true);
  let saving = $state(false);
  let error = $state('');

  const first = $derived(unbilled.projects.find((project) => chosen.includes(project.id)));
  const fits = (project: { clientId: string; currency: string }) => !first || (project.clientId === first.clientId && project.currency === first.currency);
  const input = () => ({ projectIds: $state.snapshot(chosen), dateFrom, dateTo, groupBy, taxRate: Number(taxRate) || 0 });

  async function load() {
    error = '';
    try {
      unbilled = await newestList(getUnbilled(dateFrom, dateTo));
      chosen = chosen.filter((id) => unbilled.projects.some((project) => project.id === id && project.minutes > 0));
      await show();
    } catch (err) {
      error = errorMessage(err, t('The time could not be loaded'));
    } finally {
      loading = false;
    }
  }

  async function show() {
    error = '';
    if (!chosen.length) {
      await newestPreview(Promise.resolve()); // drops an answer that is still on its way
      preview = null;
      return;
    }
    try {
      preview = await newestPreview(previewTimeInvoice(input()));
    } catch (err) {
      preview = null;
      error = errorMessage(err);
    }
  }

  async function create() {
    saving = true;
    error = '';
    try {
      const invoice = await createTimeInvoice(input());
      toast.success(t('Draft invoice created'));
      goto(`/invoices/${invoice.id}`);
    } catch (err) {
      error = errorMessage(err, t('The invoice could not be created'));
    } finally {
      saving = false;
    }
  }

  async function release(id: string) {
    try {
      await releaseTimeInvoice(id);
      toast.success(t('The time can be invoiced again'));
    } catch (err) {
      toast.error(errorMessage(err));
    }
    await load();
  }

  onMount(() => void load());
</script>

<svelte:head><title>{t('Invoice Time')} | ERP System</title></svelte:head>

<div class="mx-auto flex max-w-6xl flex-col gap-6 p-6">
  <div>
    <h1 class="text-2xl font-bold text-gray-900 dark:text-white">{t('Invoice Time')}</h1>
    <p class="text-sm text-gray-500 dark:text-gray-400">{t('Creates a draft invoice from approved, billable time. You can still change the draft before you send it.')}</p>
  </div>
  <TimeNav />
  {#if error}<Alert variant="error">{error}</Alert>{/if}
  {#each unbilled.releasable as invoice (invoice.id)}
    <Alert variant="warning">
      <span>{invoice.number ? t('Invoice {0} was cancelled or credited. {1} hours are still assigned to it.', invoice.number, duration(invoice.minutes)) : t('{0} hours are assigned to an invoice that does not exist.', duration(invoice.minutes))}</span>
      {#if $canManage}<button class="ml-2 font-medium underline" onclick={() => release(invoice.id)}>{t('Invoice this time again')}</button>{/if}
    </Alert>
  {/each}
  <div class="grid gap-3 sm:grid-cols-4">
    <Input id="dateFrom" label={t('From')} type="date" bind:value={dateFrom} on:change={load} />
    <Input id="dateTo" label={t('To')} type="date" bind:value={dateTo} on:change={load} />
    <Select id="groupBy" label={t('Lines on the invoice')} options={groupings} bind:value={groupBy} on:change={show} />
    <Input id="taxRate" label={t('VAT %')} type="number" bind:value={taxRate} on:change={show} helpText={Number(taxRate) ? '' : t('Without VAT, choose the reason on the draft')} />
  </div>
  <div class="overflow-x-auto rounded-xl border border-gray-200 bg-white dark:border-gray-700 dark:bg-gray-800">
    <table class="w-full text-sm text-gray-700 dark:text-gray-300">
      <thead class="bg-gray-50 text-left text-xs text-gray-500 dark:bg-gray-900/40">
        <tr><th class="p-3"></th><th class="p-3">{t('Client')}</th><th class="p-3">{t('Project')}</th><th class="p-3 text-right">{t('Hours to invoice')}</th><th class="p-3 text-right">{t('Value')}</th><th class="p-3 text-right">{t('Not approved yet')}</th></tr>
      </thead>
      <tbody>
        {#each unbilled.projects as project (project.id)}
          <tr class="border-t border-gray-100 dark:border-gray-700">
            <td class="p-3"><input type="checkbox" aria-label={t('Invoice {0}', project.name)} value={project.id} bind:group={chosen} disabled={!project.minutes || !fits(project)} onchange={show} /></td>
            <td class="p-3">{project.clientName}</td>
            <td class="p-3"><Link class="text-primary-600 hover:underline" href="/time/projects/{project.id}">{project.name}</Link></td>
            <td class="p-3 text-right">{duration(project.minutes)}</td>
            <td class="p-3 text-right">{money(project.value, project.currency)}</td>
            <td class="p-3 text-right">{project.pendingMinutes ? duration(project.pendingMinutes) : '—'}</td>
          </tr>
        {:else}
          <tr><td class="p-8 text-center text-gray-500" colspan="6">{loading ? t('Loading…') : t('There is no time to invoice in this period')}</td></tr>
        {/each}
      </tbody>
    </table>
  </div>
  {#if preview}
    <Card>
      <h2 class="mb-3 text-lg font-semibold text-gray-900 dark:text-white">{t('Preview')}</h2>
      {#if preview.pendingMinutes}<div class="mb-3"><Alert variant="warning">{t('{0} hours of these projects are not approved yet and will not be on the invoice.', duration(preview.pendingMinutes))}</Alert></div>{/if}
      <table class="w-full text-sm text-gray-700 dark:text-gray-300">
        <thead class="text-left text-xs text-gray-500"><tr><th class="py-2">{t('Description')}</th><th class="py-2 text-right">{t('Hours')}</th><th class="py-2 text-right">{t('Rate')}</th><th class="py-2 text-right">{t('Total')}</th></tr></thead>
        <tbody>
          {#each preview.lines as line, index (index)}
            <tr class="border-t border-gray-100 dark:border-gray-700"><td class="py-2">{line.description}</td><td class="py-2 text-right">{decimal(line.hours)}</td><td class="py-2 text-right">{money(line.rate, preview.currency)}</td><td class="py-2 text-right">{money(line.total, preview.currency)}</td></tr>
          {/each}
        </tbody>
      </table>
      <div class="mt-4 flex flex-wrap items-center justify-end gap-6">
        <p class="text-right text-sm text-gray-600 dark:text-gray-300">{t('Net {0}, VAT {1}', money(preview.subtotal, preview.currency), money(preview.tax, preview.currency))}<br /><span class="text-lg font-semibold text-gray-900 dark:text-white">{t('Total {0}', money(preview.total, preview.currency))}</span></p>
        {#if $canManage}<Button loading={saving} disabled={!preview.lines.length} on:click={create}>{t('Create Draft Invoice')}</Button>{/if}
      </div>
    </Card>
  {/if}
</div>
