<script lang="ts">
  import { t } from '$lib/i18n';
  import { untrack } from 'svelte';
  import Alert from '$lib/shared/components/display/Alert.svelte';
  import Button from '$lib/shared/components/forms/Button.svelte';
  import Checkbox from '$lib/shared/components/forms/Checkbox.svelte';
  import Input from '$lib/shared/components/forms/Input.svelte';
  import Select from '$lib/shared/components/forms/Select.svelte';
  import Textarea from '$lib/shared/components/forms/Textarea.svelte';
  import Modal from '$lib/shared/components/layout/Modal.svelte';
  import { errorMessage } from '$lib/shared/api';
  import { createTimeEntry, updateTimeEntry, type TimeEntry } from '$lib/shared/api/time';
  import { duration, parseDuration } from '../display';

  let { entry, date, places, place = '', onsaved, onclose }: {
    entry?: TimeEntry;
    date: string;
    places: { value: string; label: string }[];
    place?: string;
    onsaved: (saved: TimeEntry) => void;
    onclose: () => void;
  } = $props();

  let form = $state(
    untrack(() => ({
      place: entry ? `${entry.projectId}/${entry.positionId}` : place,
      date: entry?.date ?? date,
      time: entry ? duration(entry.minutes) : '',
      description: entry?.description ?? '',
      billable: entry?.billable ?? true
    }))
  );
  let error = $state('');
  let saving = $state(false);

  async function save(event: Event) {
    event.preventDefault();
    const [projectId, positionId] = form.place.split('/');
    const minutes = parseDuration(String(form.time));
    if (!positionId) error = t('Choose a project');
    else if (!minutes) error = t('Enter the time as 1:30 or 1.5');
    else error = '';
    if (error) return;
    saving = true;
    try {
      const input = { projectId, positionId, date: form.date, minutes, description: form.description, billable: form.billable };
      onsaved(await (entry ? updateTimeEntry(entry.id, input) : createTimeEntry(input)));
    } catch (err) {
      error = errorMessage(err, t('The time could not be saved'));
    } finally {
      saving = false;
    }
  }
</script>

<Modal open title={entry ? t('Edit Time') : t('Add Time')} on:close={onclose}>
  <form class="flex flex-col gap-4" onsubmit={save}>
    {#if error}<Alert variant="error">{error}</Alert>{/if}
    <Select id="entryPlace" label={t('Project and position')} required options={places} bind:value={form.place} placeholder={t('Choose a project')} />
    <div class="grid grid-cols-2 gap-4">
      <Input id="entryDate" label={t('Date')} type="date" required bind:value={form.date} />
      <Input id="entryTime" label={t('Time')} required placeholder="1:30" bind:value={form.time} helpText={t('Hours, as 1:30 or 1.5')} />
    </div>
    <Textarea id="entryDescription" label={t('What did you work on?')} rows={3} bind:value={form.description} />
    <Checkbox id="entryBillable" label={t('Billable to the client')} bind:checked={form.billable} />
    <div class="flex justify-end gap-3">
      <Button variant="secondary" on:click={onclose}>{t('Cancel')}</Button>
      <Button type="submit" loading={saving}>{t('Save')}</Button>
    </div>
  </form>
</Modal>
