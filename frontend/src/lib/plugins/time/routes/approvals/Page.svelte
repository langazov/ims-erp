<script lang="ts">
  import Link from '$lib/shared/components/display/Link.svelte';
  import { label, t } from '$lib/i18n';
  import { onMount } from 'svelte';
  import Alert from '$lib/shared/components/display/Alert.svelte';
  import Badge from '$lib/shared/components/display/Badge.svelte';
  import Pagination from '$lib/shared/components/data/Pagination.svelte';
  import Button from '$lib/shared/components/forms/Button.svelte';
  import Input from '$lib/shared/components/forms/Input.svelte';
  import Select from '$lib/shared/components/forms/Select.svelte';
  import Textarea from '$lib/shared/components/forms/Textarea.svelte';
  import Modal from '$lib/shared/components/layout/Modal.svelte';
  import { errorMessage } from '$lib/shared/api';
  import { changeTimeStatus, getPeople, getProjects, getTimeEntries, type TimeEntry } from '$lib/shared/api/time';
  import { toast } from '$lib/shared/stores/toast';
  import { loadAll } from '$lib/shared/utils/files';
  import { latest } from '$lib/shared/utils/latest';
  import TimeNav from '../../components/TimeNav.svelte';
  import { badge, canApprove, day, duration, entryCount, money, personName } from '../../display';

  type Option = { value: string; label: string };
  const newest = latest();
  const statuses = [{ value: '', label: t('All statuses') }, ...['submitted', 'approved', 'rejected', 'draft'].map((status) => ({ value: status, label: label(status, 'n') }))];
  let filter = $state({ status: 'submitted', userId: '', projectId: '', dateFrom: '', dateTo: '' });
  let entries: TimeEntry[] = $state([]);
  let chosen: string[] = $state([]);
  let people: Option[] = $state([]);
  let projects: Option[] = $state([]);
  let page = $state(1);
  let pageSize = $state(50);
  let total = $state(0);
  let totalPages = $state(1);
  let loading = $state(true);
  let busy = $state(false);
  let error = $state('');
  let rejecting = $state(false);
  let reason = $state('');

  const selected = $derived(entries.filter((entry) => chosen.includes(entry.id)));
  const allSubmitted = $derived(selected.length > 0 && selected.every((entry) => entry.status === 'submitted'));
  const allApproved = $derived(selected.length > 0 && selected.every((entry) => entry.status === 'approved' && !entry.invoiced));

  async function load(toPage = 1) {
    page = toPage;
    loading = true;
    error = '';
    chosen = [];
    try {
      const result = await newest(getTimeEntries({ ...filter, page, pageSize }));
      [entries, total, totalPages] = [result.data, result.total, result.totalPages];
    } catch (err) {
      error = errorMessage(err, t('The time could not be loaded'));
    } finally {
      loading = false;
    }
  }

  async function change(action: 'approve' | 'reject' | 'reopen') {
    busy = true;
    try {
      const { changed } = await changeTimeStatus($state.snapshot(chosen), action, reason.trim());
      const text = { approve: t('Approved: {0}', entryCount(changed)), reject: t('Rejected: {0}', entryCount(changed)), reopen: t('Reopened: {0}', entryCount(changed)) };
      toast.success(text[action]);
      [rejecting, reason] = [false, ''];
    } catch (err) {
      toast.error(errorMessage(err));
    } finally {
      busy = false;
    }
    await load(page);
  }

  onMount(async () => {
    void load();
    try {
      const [users, all] = await Promise.all([getPeople(), loadAll((page, pageSize) => getProjects({ page, pageSize, sortBy: 'name', sortOrder: 'asc' }))]);
      people = users.map((user) => ({ value: user.id, label: user.name }));
      projects = all.map((project) => ({ value: project.id, label: `${project.name} (${project.clientName})` }));
    } catch {
      // The list works without these filters
    }
  });
</script>

<svelte:head><title>{t('Approve Time')} | ERP System</title></svelte:head>

<div class="mx-auto flex max-w-6xl flex-col gap-6 p-6">
  <h1 class="text-2xl font-bold text-gray-900 dark:text-white">{t('Approve Time')}</h1>
  <TimeNav />
  {#if error}<Alert variant="error">{error}</Alert>{/if}
  <div class="grid gap-3 sm:grid-cols-3 lg:grid-cols-5">
    <Select id="status" label={t('Status')} options={statuses} bind:value={filter.status} on:change={() => load()} />
    <Select id="person" label={t('Person')} options={[{ value: '', label: t('Everyone') }, ...people]} bind:value={filter.userId} on:change={() => load()} />
    <Select id="project" label={t('Project')} options={[{ value: '', label: t('All projects') }, ...projects]} bind:value={filter.projectId} on:change={() => load()} />
    <Input id="dateFrom" label={t('From')} type="date" bind:value={filter.dateFrom} on:change={() => load()} />
    <Input id="dateTo" label={t('To')} type="date" bind:value={filter.dateTo} on:change={() => load()} />
  </div>
  {#if $canApprove}
    <div class="flex flex-wrap items-center gap-3">
      <Button loading={busy} disabled={!allSubmitted} on:click={() => change('approve')}>{t('Approve')}</Button>
      <Button variant="danger" disabled={!allSubmitted || busy} on:click={() => (rejecting = true)}>{t('Reject')}</Button>
      <Button variant="secondary" disabled={!allApproved || busy} on:click={() => change('reopen')}>{t('Take Back Approval')}</Button>
      <span class="text-sm text-gray-500 dark:text-gray-400">{t('Selected: {0}, {1} hours', selected.length, duration(selected.reduce((sum, entry) => sum + entry.minutes, 0)))}</span>
    </div>
  {/if}
  <div class="overflow-x-auto rounded-xl border border-gray-200 bg-white dark:border-gray-700 dark:bg-gray-800">
    <table class="w-full text-sm text-gray-700 dark:text-gray-300">
      <thead class="bg-gray-50 text-left text-xs text-gray-500 dark:bg-gray-900/40">
        <tr>
          <th class="p-3"><input type="checkbox" aria-label={t('Select all')} checked={entries.length > 0 && chosen.length === entries.length} onchange={(event) => (chosen = event.currentTarget.checked ? entries.map((entry) => entry.id) : [])} /></th>
          <th class="p-3">{t('Date')}</th><th class="p-3">{t('Person')}</th><th class="p-3">{t('Project')}</th><th class="p-3">{t('Description')}</th>
          <th class="p-3 text-right">{t('Hours')}</th><th class="p-3 text-right">{t('Rate')}</th><th class="p-3">{t('Status')}</th>
        </tr>
      </thead>
      <tbody>
        {#each entries as entry (entry.id)}
          <tr class="border-t border-gray-100 align-top dark:border-gray-700">
            <td class="p-3"><input type="checkbox" aria-label={t('Select the time of {0}, {1}', personName(entry.userName), day(entry.date))} value={entry.id} bind:group={chosen} /></td>
            <td class="whitespace-nowrap p-3">{day(entry.date)}</td>
            <td class="p-3">{personName(entry.userName)}<br /><span class="text-xs text-gray-500">{entry.positionName}</span></td>
            <td class="p-3">{entry.projectName}</td>
            <td class="max-w-xs whitespace-pre-line p-3">{entry.description || '—'}</td>
            <td class="p-3 text-right font-medium">{duration(entry.minutes)}{#if !entry.billable}<br /><span class="text-xs font-normal text-gray-500">{t('Not billable')}</span>{/if}</td>
            <td class="whitespace-nowrap p-3 text-right">{entry.currency ? money(entry.rate ?? 0, entry.currency) : '—'}</td>
            <td class="p-3">
              <Badge variant={badge(entry).variant}>{badge(entry).label}</Badge>
              {#if entry.invoiceNumber}<br /><Link class="text-xs text-primary-600 hover:underline" href="/invoices/{entry.invoiceId}">{entry.invoiceNumber}</Link>{/if}
            </td>
          </tr>
        {:else}
          <tr><td class="p-8 text-center text-gray-500" colspan="8">{loading ? t('Loading…') : t('No time entries found')}</td></tr>
        {/each}
      </tbody>
    </table>
  </div>
  {#if totalPages > 1}
    <Pagination currentPage={page} {totalPages} totalItems={total} bind:pageSize on:pageChange={(event) => load(event.detail)} />
  {/if}
</div>

<Modal bind:open={rejecting} title={t('Reject Time')}>
  <Textarea id="rejectReason" label={t('Reason')} required rows={3} bind:value={reason} />
  <svelte:fragment slot="footer">
    <Button variant="secondary" on:click={() => (rejecting = false)}>{t('Cancel')}</Button>
    <Button variant="danger" loading={busy} disabled={!reason.trim()} on:click={() => change('reject')}>{t('Reject')}</Button>
  </svelte:fragment>
</Modal>
