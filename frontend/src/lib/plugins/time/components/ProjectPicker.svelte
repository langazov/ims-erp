<script lang="ts">
  import { t } from '$lib/i18n';
  import { onMount } from 'svelte';
  import Select from '$lib/shared/components/forms/Select.svelte';
  import { getProjects, type Project } from '$lib/shared/api/time';
  import { loadAll } from '$lib/shared/utils/files';
  import { canSeeProjects } from '../display';

  /**
   * Chooses the project of an order, invoice or bill. With a client, only its projects
   * can be chosen. A project that is already chosen also chooses the client. Nothing is
   * shown if there is nothing to choose.
   */
  let { id = 'project', value = $bindable(''), clientId = $bindable(), helpText = '' }: { id?: string; value?: string; clientId?: string; helpText?: string } = $props();

  let projects: Project[] = $state([]);
  let loaded = $state(false);
  const options = $derived(projects.filter((project) => !clientId || project.clientId === clientId));

  onMount(async () => {
    if ($canSeeProjects) {
      projects = await loadAll((page, pageSize) => getProjects({ page, pageSize, status: 'active', sortBy: 'name', sortOrder: 'asc' })).catch(() => []);
      const chosen = projects.find((project) => project.id === value);
      if (chosen && clientId === '') clientId = chosen.clientId;
    }
    loaded = true;
  });

  $effect(() => {
    if (loaded && value && !options.some((project) => project.id === value)) value = '';
  });
</script>

{#if options.length}
  <Select {id} label={t('Project')} {helpText} bind:value options={[{ value: '', label: t('No project') }, ...options.map((project) => ({ value: project.id, label: clientId ? project.name : `${project.name} (${project.clientName})` }))]} />
{/if}
