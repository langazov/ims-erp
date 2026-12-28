<script lang="ts">
  import Link from '$lib/shared/components/display/Link.svelte';
  import { label, t } from '$lib/i18n';
  import { onMount, untrack } from 'svelte';
  import Alert from '$lib/shared/components/display/Alert.svelte';
  import Button from '$lib/shared/components/forms/Button.svelte';
  import Input from '$lib/shared/components/forms/Input.svelte';
  import Select from '$lib/shared/components/forms/Select.svelte';
  import Textarea from '$lib/shared/components/forms/Textarea.svelte';
  import Card from '$lib/shared/components/layout/Card.svelte';
  import { currencyOptions } from '$lib/plugins/invoices/form';
  import { errorMessage } from '$lib/shared/api';
  import { getClients } from '$lib/shared/api/clients';
  import { getCompany } from '$lib/shared/api/invoices';
  import { createProject, getPeople, getPositions, updateProject, type Position, type Project } from '$lib/shared/api/time';
  import { loadAll } from '$lib/shared/utils/files';
  import { personName } from '../display';

  let { project, defaults = {}, onsaved, oncancel }: { project?: Project; defaults?: Partial<Pick<Project, 'name' | 'clientId' | 'currency' | 'billing'>>; onsaved: (saved: Project) => void; oncancel: () => void } = $props();

  type Row = { key: string; userId: string; positionId: string; rate: number | null };
  const newRow = (): Row => ({ key: crypto.randomUUID(), userId: '', positionId: '', rate: null });

  let form = $state(
    untrack(() => ({
      name: project?.name ?? defaults.name ?? '', clientId: project?.clientId ?? defaults.clientId ?? '', currency: project?.currency ?? defaults.currency ?? 'EUR', status: project?.status ?? 'active',
      billing: project?.billing ?? defaults.billing ?? 'hourly',
      purchaseOrder: project?.purchaseOrder ?? '', description: project?.description ?? ''
    }))
  );
  let rows: Row[] = $state(untrack(() => (project ? project.members.map(({ userId, positionId, rate }) => ({ key: crypto.randomUUID(), userId, positionId, rate: rate ?? 0 })) : [newRow()])));
  let clients: { value: string; label: string }[] = $state([]);
  let people: { id: string; name: string }[] = $state([]);
  let positions: Position[] = $state([]);
  let error = $state('');
  let saving = $state(false);
  const cell = 'w-full rounded-lg border border-gray-300 bg-white px-3 py-2 text-sm text-gray-900 focus:outline-none focus:ring-2 focus:ring-primary-500 dark:border-gray-600 dark:bg-gray-800 dark:text-gray-100';
  const statuses = [{ value: 'active', label: label('active') }, { value: 'archived', label: label('archived') }];

  const billings = [{ value: 'hourly', label: t('Paid by the hour') }, { value: 'fixed', label: t('Fixed price') }];

  onMount(async () => {
    try {
      const [allClients, users, allPositions] = await Promise.all([
        loadAll((page, pageSize) => getClients({ page, pageSize, status: 'active', sortBy: 'name', sortOrder: 'asc' })), getPeople(), getPositions()
      ]);
      clients = allClients.map((client) => ({ value: client.id, label: client.name }));
      if (project && !clients.some((client) => client.value === project.clientId)) clients.unshift({ value: project.clientId, label: project.clientName });
      // Someone whose account is not active any more stays on the project
      const former = (project?.members ?? []).filter((member) => !users.some((user) => user.id === member.userId));
      people = [...users, ...new Map(former.map((member) => [member.userId, { id: member.userId, name: personName(member.userName) }])).values()];
      positions = allPositions;
      if (!project && !defaults.currency) form.currency = (await getCompany()).currency || form.currency;
    } catch (err) {
      error = errorMessage(err, t('The data for this form could not be loaded'));
    }
  });

  function suggestRate(row: Row) {
    row.rate = positions.find((position) => position.id === row.positionId)?.rate ?? null;
  }

  async function save(event: Event) {
    event.preventDefault();
    const used = rows.filter((row) => row.userId || row.positionId);
    if (!form.name.trim()) error = t('Name is required');
    else if (!form.clientId) error = t('Client is required');
    else if (used.some((row) => !row.userId || !row.positionId || row.rate === null)) error = t('Choose a person, a position and a rate in every row');
    else error = '';
    if (error) return;
    saving = true;
    try {
      const input = { ...$state.snapshot(form), members: used.map(({ userId, positionId, rate }) => ({ userId, positionId, rate: rate ?? 0 })) };
      onsaved(await (project ? updateProject(project.id, input) : createProject(input)));
    } catch (err) {
      error = errorMessage(err, t('The project could not be saved'));
    } finally {
      saving = false;
    }
  }
</script>

<form class="flex flex-col gap-6" onsubmit={save}>
  {#if error}<Alert variant="error">{error}</Alert>{/if}
  <Card>
    <div class="grid grid-cols-1 gap-4 sm:grid-cols-2">
      <Input id="projectName" label={t('Name')} required bind:value={form.name} />
      <Select id="projectClient" label={t('Client')} required options={clients} bind:value={form.clientId} placeholder={t('Select a client')} />
      <Select id="projectBilling" label={t('How it is paid')} options={billings} bind:value={form.billing} helpText={form.billing === 'fixed' ? t('Invoice the order or the agreed price. Time is only used for statistics.') : t('Approved time can be invoiced')} />
      <Select id="projectCurrency" label={t('Currency')} options={currencyOptions} bind:value={form.currency} />
      <Input id="projectOrder" label={t('Purchase order')} bind:value={form.purchaseOrder} helpText={t('Copied to the invoices of the project')} />
      {#if project}<Select id="projectStatus" label={t('Status')} options={statuses} bind:value={form.status} helpText={t('No time can be entered for an archived project')} />{/if}
    </div>
    <div class="mt-4"><Textarea id="projectDescription" label={t('Description')} rows={2} bind:value={form.description} /></div>
  </Card>
  <Card>
    <div class="mb-1 flex items-center justify-between">
      <h2 class="text-lg font-semibold text-gray-900 dark:text-white">{t('Team')}</h2>
      <Button size="sm" variant="secondary" on:click={() => rows.push(newRow())}>{t('+ Add Member')}</Button>
    </div>
    <p class="mb-4 text-sm text-gray-500 dark:text-gray-400">{t('Add a person once for each position they have on this project. A new rate applies to time that is approved from then on.')}</p>
    {#if !positions.length}<p class="mb-4 text-sm"><Link class="text-primary-600 hover:underline" href="/time/positions">{t('Add positions first')}</Link></p>{/if}
    <div class="flex flex-col gap-3">
      {#each rows as row, index (row.key)}
        <div class="grid items-end gap-3 text-xs text-gray-500 dark:text-gray-400 sm:grid-cols-[1.5fr_1.5fr_8rem_2rem]">
          <label>{t('Person')}
            <select id="member-{index}" class={cell} bind:value={row.userId}>
              <option value="">{t('Choose a person')}</option>
              {#each people as person (person.id)}<option value={person.id}>{person.name}</option>{/each}
            </select>
          </label>
          <label>{t('Position')}
            <select id="position-{index}" class={cell} bind:value={row.positionId} onchange={() => suggestRate(row)}>
              <option value="">{t('Choose a position')}</option>
              {#each positions as position (position.id)}<option value={position.id}>{position.name}</option>{/each}
            </select>
          </label>
          <label>{t('Rate per hour, {0}', form.currency)}<input id="rate-{index}" class={cell} type="number" min="0" step="0.01" bind:value={row.rate} /></label>
          <button type="button" class="pb-2 text-lg text-gray-400 hover:text-red-600" aria-label={t('Remove this member')} onclick={() => (rows = rows.filter((other) => other.key !== row.key))}>×</button>
        </div>
      {/each}
    </div>
  </Card>
  <div class="flex justify-end gap-3">
    <Button variant="secondary" on:click={oncancel}>{t('Cancel')}</Button>
    <Button type="submit" loading={saving}>{t('Save Project')}</Button>
  </div>
</form>
