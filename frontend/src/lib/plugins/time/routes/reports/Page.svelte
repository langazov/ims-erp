<script lang="ts">
  import { fitTable } from '$lib/shared/actions/fitTable';
  import { t } from '$lib/i18n';
  import { onMount } from 'svelte';
  import { page } from '$lib/router';
  import Alert from '$lib/shared/components/display/Alert.svelte';
  import BarChart from '$lib/shared/components/display/charts/BarChart.svelte';
  import Button from '$lib/shared/components/forms/Button.svelte';
  import Input from '$lib/shared/components/forms/Input.svelte';
  import Select from '$lib/shared/components/forms/Select.svelte';
  import Card from '$lib/shared/components/layout/Card.svelte';
  import { errorMessage } from '$lib/shared/api';
  import { getPeople, getProjects, getTimeReport, type TimeReport } from '$lib/shared/api/time';
  import { loadAll, saveFile } from '$lib/shared/utils/files';
  import { latest } from '$lib/shared/utils/latest';
  import GroupTable from '../../components/GroupTable.svelte';
  import { amounts, canManage, chartData, duration, personName, reportCsv, seesEveryone, share, today } from '../../display';

  const newest = latest();
  let filter = $state({ dateFrom: `${today().slice(0, 7)}-01`, dateTo: today(), userId: '', projectId: $page.url.searchParams.get('projectId') ?? '' });
  let people: { value: string; label: string }[] = $state([]);
  let projects: { value: string; label: string }[] = $state([]);
  let report = $state<TimeReport | null>(null);
  let expanded: string[] = $state([]);
  let error = $state('');

  const tiles = $derived(
    report
      ? [
          { label: t('Hours'), value: duration(report.total.minutes) },
          { label: t('Billable'), value: `${duration(report.total.billableMinutes)} (${share(report.total.billableMinutes, report.total.minutes)}%)` },
          { label: t('Approved'), value: duration(report.total.approvedMinutes) },
          ...($canManage ? [{ label: t('Value'), value: amounts(report.total.value) }, { label: t('Invoiced'), value: amounts(report.total.invoiced) }] : [])
        ]
      : []
  );

  async function load() {
    error = '';
    try {
      report = await newest(getTimeReport({ ...filter }));
    } catch (err) {
      error = errorMessage(err, t('The statistics could not be loaded'));
    }
  }

  const toggle = (id: string) => (expanded = expanded.includes(id) ? expanded.filter((other) => other !== id) : [...expanded, id]);

  onMount(async () => {
    void load();
    try {
      const all = await loadAll((page, pageSize) => getProjects({ page, pageSize, sortBy: 'name', sortOrder: 'asc' }));
      projects = all.map((project) => ({ value: project.id, label: `${project.name} (${project.clientName})` }));
      if ($seesEveryone) people = (await getPeople()).map((person) => ({ value: person.id, label: person.name }));
    } catch {
      // The statistics work without these filters
    }
  });
</script>

<svelte:head><title>{t('Time Statistics')} | ERP System</title></svelte:head>

<div class="page-container flex flex-col gap-5">
  <div class="flex flex-wrap items-center justify-between gap-3">
    <h1 class="page-title">{t('Time Statistics')}</h1>
    <Button variant="secondary" disabled={!report?.developers.length} on:click={() => report && saveFile(`time-${filter.dateFrom}-${filter.dateTo}.csv`, '\uFEFF' + reportCsv(report), 'text/csv;charset=utf-8')}>{t('Export CSV')}</Button>
  </div>
  {#if error}<Alert variant="error">{error}</Alert>{/if}
  <div class="grid grid-cols-1 gap-3 sm:grid-cols-4">
    <Input id="dateFrom" label={t('From')} type="date" bind:value={filter.dateFrom} on:change={load} />
    <Input id="dateTo" label={t('To')} type="date" bind:value={filter.dateTo} on:change={load} />
    <Select id="project" label={t('Project')} options={[{ value: '', label: t('All projects') }, ...projects]} bind:value={filter.projectId} on:change={load} />
    {#if $seesEveryone}<Select id="person" label={t('Person')} options={[{ value: '', label: t('Everyone') }, ...people]} bind:value={filter.userId} on:change={load} />{/if}
  </div>
  {#if report}
    <div class="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-5">
      {#each tiles as tile (tile.label)}
        <Card><p class="text-xs text-gray-500 dark:text-gray-400">{tile.label}</p><p class="mt-1 text-lg font-semibold text-gray-900 dark:text-white">{tile.value}</p></Card>
      {/each}
    </div>
    {#if report.days.length}<BarChart title={report.days.length > 31 ? t('Hours per month') : t('Hours per day')} data={chartData(report.days)} height={200} />{/if}
    <div class="overflow-x-auto rounded-lg border border-gray-200 bg-white dark:border-gray-700 dark:bg-gray-800">
      <table use:fitTable class="w-full text-sm text-gray-700 dark:text-gray-300">
        <thead class="bg-gray-50 text-left text-xs text-gray-500 dark:bg-gray-900/40">
          <tr>
            <th class="p-3">{t('Developer')}</th><th class="p-3 text-right">{t('Hours')}</th><th class="p-3 text-right">{t('Days')}</th><th class="p-3 text-right">{t('Hours per day')}</th>
            <th class="p-3 text-right">{t('Billable')}</th><th class="p-3 text-right">{t('Approved')}</th>
            {#if $canManage}<th class="p-3 text-right">{t('Value')}</th><th class="p-3 text-right">{t('Invoiced')}</th>{/if}
          </tr>
        </thead>
        <tbody>
          {#each report.developers as developer (developer.id)}
            <tr class="border-t border-gray-100 dark:border-gray-700">
              <td class="p-3"><button class="font-medium text-primary-600 hover:underline" aria-expanded={expanded.includes(developer.id)} onclick={() => toggle(developer.id)}>{expanded.includes(developer.id) ? '▾' : '▸'} {personName(developer.name)}</button></td>
              <td class="p-3 text-right">{duration(developer.minutes)}</td>
              <td class="p-3 text-right">{developer.days}</td>
              <td class="p-3 text-right">{duration(Math.round(developer.minutes / Math.max(developer.days, 1)))}</td>
              <td class="p-3 text-right">{share(developer.billableMinutes, developer.minutes)}%</td>
              <td class="p-3 text-right">{duration(developer.approvedMinutes)}</td>
              {#if $canManage}<td class="p-3 text-right">{amounts(developer.value)}</td><td class="p-3 text-right">{amounts(developer.invoiced)}</td>{/if}
            </tr>
            {#if expanded.includes(developer.id)}
              <tr class="bg-gray-50 dark:bg-gray-900/40">
                <td colspan="8" class="p-4"><div class="grid grid-cols-1 gap-5 lg:grid-cols-2"><GroupTable title={t('Project')} groups={developer.projects} /><GroupTable title={t('Position')} groups={developer.positions} /></div></td>
              </tr>
            {/if}
          {:else}
            <tr><td class="p-8 text-center text-gray-500" colspan="8">{t('No time was entered in this period')}</td></tr>
          {/each}
        </tbody>
      </table>
    </div>
    {#if report.developers.length}
      <div class="grid grid-cols-1 gap-5 lg:grid-cols-2">
        <Card><GroupTable title={t('Project')} groups={report.projects} /></Card>
        <Card><GroupTable title={t('Position')} groups={report.positions} /></Card>
      </div>
    {/if}
    {#if $canManage}<p class="text-xs text-gray-500 dark:text-gray-400">{t('Value and invoiced amounts count approved, billable time at its hourly rate. Invoices round the hours of each line, so they can differ by cents.')}</p>{/if}
  {/if}
</div>
