<script lang="ts">
  import { t } from '$lib/i18n';
  import { onMount } from 'svelte';
  import { goto, page } from '$lib/router';
  import Alert from '$lib/shared/components/display/Alert.svelte';
  import { errorMessage } from '$lib/shared/api';
  import { getProject, type Project } from '$lib/shared/api/time';
  import { toast } from '$lib/shared/stores/toast';
  import ProjectForm from '../../../../components/ProjectForm.svelte';

  const id = $page.params.id;
  let project = $state<Project | null>(null);
  let error = $state('');

  onMount(async () => {
    try {
      project = await getProject(id);
    } catch (err) {
      error = errorMessage(err, t('The project could not be loaded'));
    }
  });
</script>

<svelte:head><title>{t('Edit Project')} | ERP System</title></svelte:head>

<div class="mx-auto flex max-w-4xl flex-col gap-6 p-6">
  <h1 class="text-2xl font-bold text-gray-900 dark:text-white">{t('Edit Project')}</h1>
  {#if error}<Alert variant="error">{error}</Alert>{/if}
  {#if project}
    <ProjectForm {project} onsaved={() => { toast.success(t('Project saved')); goto(`/time/projects/${id}`); }} oncancel={() => goto(`/time/projects/${id}`)} />
  {/if}
</div>
