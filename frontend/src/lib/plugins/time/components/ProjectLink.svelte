<script lang="ts">
  import Link from '$lib/shared/components/display/Link.svelte';
  import { t } from '$lib/i18n';
  import Button from '$lib/shared/components/forms/Button.svelte';
  import Modal from '$lib/shared/components/layout/Modal.svelte';
  import { errorMessage } from '$lib/shared/api';
  import { toast } from '$lib/shared/stores/toast';
  import { canSeeProjects } from '../display';
  import ProjectPicker from './ProjectPicker.svelte';

  /** Shows the projects of an order, invoice or bill and changes them. */
  let { projects, clientId, editable, save }: { projects: { id: string; name: string }[]; clientId?: string; editable: boolean; save: (projectId: string | null) => Promise<void> } = $props();

  let open = $state(false);
  let chosen = $state('');
  let saving = $state(false);

  function edit() {
    chosen = projects.length === 1 ? projects[0].id : '';
    open = true;
  }

  async function submit(event: Event) {
    event.preventDefault();
    saving = true;
    try {
      await save(chosen || null);
      toast.success(t('Project saved'));
      open = false;
    } catch (err) {
      toast.error(errorMessage(err, t('The project could not be saved')));
    } finally {
      saving = false;
    }
  }
</script>

<span data-testid="project-link">
  {#each projects as project, index (project.id)}{index ? ', ' : ''}{#if $canSeeProjects}<Link class="text-primary-600 hover:underline" href="/time/projects/{project.id}">{project.name}</Link>{:else}{project.name}{/if}{:else}—{/each}
  {#if editable && $canSeeProjects}<button type="button" class="ml-2 text-xs text-gray-500 underline hover:text-primary-600" onclick={edit}>{t('Change project')}</button>{/if}
</span>

<Modal bind:open title={t('Change project')} size="sm">
  {#if open}
    <form class="space-y-4 text-left" onsubmit={submit}>
      <ProjectPicker id="linkProject" bind:value={chosen} {clientId} />
      <p class="text-sm text-gray-500 dark:text-gray-400">{clientId ? t('You can choose active projects of this client.') : t('You can choose active projects.')}</p>
      <div class="flex justify-end"><Button type="submit" loading={saving}>{t('Save')}</Button></div>
    </form>
  {/if}
</Modal>
