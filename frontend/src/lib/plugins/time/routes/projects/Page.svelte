<script lang="ts">
  import Link from '$lib/shared/components/display/Link.svelte';
  import { label, t } from '$lib/i18n';
  import { onMount } from 'svelte';
  import { goto } from '$lib/router';
  import Alert from '$lib/shared/components/display/Alert.svelte';
  import Badge from '$lib/shared/components/display/Badge.svelte';
  import Pagination from '$lib/shared/components/data/Pagination.svelte';
  import Table from '$lib/shared/components/data/Table.svelte';
  import Button from '$lib/shared/components/forms/Button.svelte';
  import Input from '$lib/shared/components/forms/Input.svelte';
  import Select from '$lib/shared/components/forms/Select.svelte';
  import { errorMessage } from '$lib/shared/api';
  import { getProjects, type Project } from '$lib/shared/api/time';
  import { latest } from '$lib/shared/utils/latest';
  import TimeNav from '../../components/TimeNav.svelte';
  import { canManage, personName } from '../../display';

  const newest = latest();
  const columns = [
    { key: 'name', label: t('Name') },
    { key: 'clientName', label: t('Client') },
    { key: 'members', label: t('Team') },
    { key: 'status', label: t('Status') }
  ];
  const statuses = [{ value: '', label: t('All statuses') }, { value: 'active', label: label('active') }, { value: 'archived', label: label('archived') }];
  let projects: Project[] = $state([]);
  let search = $state('');
  let status = $state('active');
  let page = $state(1);
  let pageSize = $state(25);
  let total = $state(0);
  let totalPages = $state(1);
  let loading = $state(true);
  let error = $state('');

  const team = (project: Project): string => [...new Map(project.members.map((member) => [member.userId, personName(member.userName)])).values()].join(', ') || '—';

  async function load(toPage = 1) {
    page = toPage;
    loading = true;
    error = '';
    try {
      const result = await newest(getProjects({ search: search.trim(), status, page, pageSize, sortBy: 'name', sortOrder: 'asc' }));
      [projects, total, totalPages] = [result.data, result.total, result.totalPages];
    } catch (err) {
      error = errorMessage(err, t('The projects could not be loaded'));
    } finally {
      loading = false;
    }
  }

  onMount(() => void load());
</script>

<svelte:head><title>{t('Projects')} | ERP System</title></svelte:head>

<div class="mx-auto flex max-w-6xl flex-col gap-6 p-6">
  <div class="flex flex-wrap items-center justify-between gap-3">
    <h1 class="text-2xl font-bold text-gray-900 dark:text-white">{t('Projects')}</h1>
    {#if $canManage}<Button needs={['time:manage', 'client:read']} on:click={() => goto('/time/projects/new')}>{t('New Project')}</Button>{/if}
  </div>
  <TimeNav />
  {#if error}<Alert variant="error">{error}</Alert>{/if}
  <form class="flex flex-wrap items-end gap-3" onsubmit={(event) => { event.preventDefault(); load(); }}>
    <div class="w-72"><Input id="search" type="search" placeholder={t('Search by project or client')} bind:value={search} /></div>
    <div class="w-44"><Select id="status" options={statuses} bind:value={status} on:change={() => load()} /></div>
    <Button type="submit" variant="secondary">{t('Search')}</Button>
  </form>
  <Table {columns} data={projects} {loading} emptyMessage={t('No projects found')}>
    <svelte:fragment slot="cell" let:row let:column>
      {#if column.key === 'name'}<Link class="font-medium text-primary-600 hover:underline" href="/time/projects/{row.id}">{row.name}</Link>
      {:else if column.key === 'clientName'}{row.clientName || '—'}
      {:else if column.key === 'members'}{team(row)}
      {:else}<Badge variant={row.status === 'active' ? 'green' : 'gray'}>{label(row.status)}</Badge>{/if}
    </svelte:fragment>
  </Table>
  {#if totalPages > 1}
    <Pagination currentPage={page} {totalPages} totalItems={total} bind:pageSize on:pageChange={(event) => load(event.detail)} />
  {/if}
</div>
