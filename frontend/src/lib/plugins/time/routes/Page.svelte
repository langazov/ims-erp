<script lang="ts">
  import { t } from '$lib/i18n';
  import { onMount } from 'svelte';
  import Alert from '$lib/shared/components/display/Alert.svelte';
  import Badge from '$lib/shared/components/display/Badge.svelte';
  import Button from '$lib/shared/components/forms/Button.svelte';
  import Card from '$lib/shared/components/layout/Card.svelte';
  import { errorMessage } from '$lib/shared/api';
  import { changeTimeStatus, deleteTimeEntry, getProjects, getTimeEntries, type TimeEntry } from '$lib/shared/api/time';
  import { currentUser } from '$lib/shared/stores/auth';
  import { toast } from '$lib/shared/stores/toast';
  import { loadAll } from '$lib/shared/utils/files';
  import { latest } from '$lib/shared/utils/latest';
  import EntryModal from '../components/EntryModal.svelte';
  import TimeNav from '../components/TimeNav.svelte';
  import TimerBar from '../components/TimerBar.svelte';
  import { addDays, assignments, badge, canTrack, day, duration, entryCount, today, weekStart } from '../display';

  const newest = latest();
  const userId = $currentUser?.id ?? '';
  let week = $state(weekStart(today()));
  let entries: TimeEntry[] = $state([]);
  let places: { value: string; label: string }[] = $state([]);
  let place = $state('');
  let ready = $state(false);
  let error = $state('');
  let busy = $state(false);
  let editing = $state<{ entry?: TimeEntry; date: string } | null>(null);

  const days = $derived(Array.from({ length: 7 }, (_, i) => addDays(week, i)));
  const total = $derived(sum(entries));
  const billable = $derived(sum(entries.filter((entry) => entry.billable)));
  const open = $derived(entries.filter((entry) => entry.status === 'draft' || entry.status === 'rejected'));

  function sum(list: TimeEntry[]): number {
    return list.reduce((minutes, entry) => minutes + entry.minutes, 0);
  }

  async function load() {
    error = '';
    try {
      const period = { userId, dateFrom: week, dateTo: addDays(week, 6) };
      entries = await newest(loadAll((page, pageSize) => getTimeEntries({ ...period, page, pageSize })));
    } catch (err) {
      error = errorMessage(err, t('The time could not be loaded'));
    }
  }

  function show(monday: string) {
    week = monday;
    void load();
  }

  async function run(action: () => Promise<unknown>) {
    busy = true;
    try {
      await action();
    } catch (err) {
      toast.error(errorMessage(err));
    } finally {
      busy = false;
    }
    await load();
  }

  const submit = () =>
    run(async () => {
      const { changed } = await changeTimeStatus(open.map((entry) => entry.id), 'submit');
      toast.success(t('Sent for approval: {0}', entryCount(changed)));
    });

  onMount(async () => {
    void load();
    try {
      places = assignments(await loadAll((page, pageSize) => getProjects({ status: 'active', page, pageSize, sortBy: 'name', sortOrder: 'asc' })), userId);
      if (!place && places.length === 1) place = places[0].value;
    } catch (err) {
      error = errorMessage(err, t('The projects could not be loaded'));
    } finally {
      ready = true;
    }
  });
</script>

<svelte:head><title>{t('My Time')} | ERP System</title></svelte:head>

<div class="mx-auto flex max-w-6xl flex-col gap-6 p-6">
  <h1 class="text-2xl font-bold text-gray-900 dark:text-white">{t('Time Tracking')}</h1>
  <TimeNav />
  {#if error}<Alert variant="error">{error}</Alert>{/if}
  {#if ready && !places.length}
    <Alert variant="info">{t('You are not on any active project yet. Someone who manages time has to add you to the team of a project.')}</Alert>
  {:else if $canTrack}
    <TimerBar {places} bind:place onstopped={load} />
  {/if}

  <div class="flex flex-wrap items-center justify-between gap-3">
    <div class="flex items-center gap-2">
      <Button variant="secondary" size="sm" on:click={() => show(addDays(week, -7))}>{t('← Previous')}</Button>
      <Button variant="secondary" size="sm" on:click={() => show(weekStart(today()))}>{t('This Week')}</Button>
      <Button variant="secondary" size="sm" on:click={() => show(addDays(week, 7))}>{t('Next →')}</Button>
      <span class="ml-2 text-sm font-medium text-gray-900 dark:text-white">{day(week)} – {day(addDays(week, 6))}</span>
    </div>
    <div class="flex items-center gap-4">
      <span class="text-sm text-gray-500 dark:text-gray-400">{t('Total {0}, billable {1}', duration(total), duration(billable))}</span>
      {#if $canTrack}<Button loading={busy} disabled={!open.length} on:click={submit}>{t('Submit Week')}</Button>{/if}
    </div>
  </div>

  <Card>
    <div class="divide-y divide-gray-100 dark:divide-gray-700">
      {#each days as date (date)}
        {@const list = entries.filter((entry) => entry.date === date)}
        <section class="py-3 first:pt-0 last:pb-0" data-date={date}>
          <div class="flex items-center justify-between">
            <h2 class="text-sm font-semibold {date === today() ? 'text-primary-600' : 'text-gray-700 dark:text-gray-200'}">{day(date, { weekday: 'long', month: 'short', day: 'numeric' })}</h2>
            <div class="flex items-center gap-3">
              <span class="text-sm font-medium text-gray-900 dark:text-white">{duration(sum(list))}</span>
              {#if $canTrack}
                <button class="text-sm text-primary-600 hover:underline disabled:opacity-40" disabled={!places.length || date > today()} aria-label={t('Add time on {0}', day(date))} onclick={() => (editing = { date })}>{t('+ Add')}</button>
              {/if}
            </div>
          </div>
          {#each list as entry (entry.id)}
            <div class="mt-2 flex flex-wrap items-center gap-3 rounded-lg bg-gray-50 px-3 py-2 text-sm dark:bg-gray-900/40">
              <div class="min-w-48 flex-1">
                <p class="font-medium text-gray-900 dark:text-white">{entry.projectName} <span class="font-normal text-gray-500 dark:text-gray-400">· {entry.positionName}</span></p>
                {#if entry.description}<p class="whitespace-pre-line text-gray-600 dark:text-gray-300">{entry.description}</p>{/if}
                {#if entry.status === 'rejected'}<p class="text-red-600">{t('Rejected: {0}', entry.rejectReason)}</p>{/if}
              </div>
              {#if !entry.billable}<span class="text-xs text-gray-500">{t('Not billable')}</span>{/if}
              <Badge variant={badge(entry).variant}>{badge(entry).label}</Badge>
              <span class="w-12 text-right font-medium text-gray-900 dark:text-white">{duration(entry.minutes)}</span>
              <div class="flex w-28 justify-end gap-3">
                {#if $canTrack && (entry.status === 'draft' || entry.status === 'rejected')}
                  <button class="text-primary-600 hover:underline" onclick={() => (editing = { entry, date })}>{t('Edit')}</button>
                  <button class="text-red-600 hover:underline" disabled={busy} onclick={() => run(() => deleteTimeEntry(entry.id))}>{t('Delete')}</button>
                {:else if $canTrack && entry.status === 'submitted'}
                  <button class="text-primary-600 hover:underline" disabled={busy} onclick={() => run(() => changeTimeStatus([entry.id], 'withdraw'))}>{t('Withdraw')}</button>
                {/if}
              </div>
            </div>
          {/each}
        </section>
      {/each}
    </div>
  </Card>
</div>

{#if editing}
  <EntryModal
    entry={editing.entry}
    date={editing.date}
    {places}
    {place}
    onclose={() => (editing = null)}
    onsaved={(saved) => {
      place = `${saved.projectId}/${saved.positionId}`;
      editing = null;
      void load();
    }}
  />
{/if}
