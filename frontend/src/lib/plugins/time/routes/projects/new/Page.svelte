<script lang="ts">
  import { t } from '$lib/i18n';
  import { onMount } from 'svelte';
  import { goto, page } from '$lib/router';
  import Alert from '$lib/shared/components/display/Alert.svelte';
  import { errorMessage } from '$lib/shared/api';
  import { getOrderById, setOrderProject, type Order } from '$lib/shared/api/orders';
  import type { Project } from '$lib/shared/api/time';
  import { toast } from '$lib/shared/stores/toast';
  import ProjectForm from '../../../components/ProjectForm.svelte';

  const orderId = $page.url.searchParams.get('orderId');
  const clientId = $page.url.searchParams.get('clientId') ?? '';
  const back = orderId ? `/orders/${orderId}` : '/time/projects';
  let order = $state<Order | null>(null);
  let error = $state('');

  onMount(async () => {
    if (!orderId) return;
    try {
      order = await getOrderById(orderId);
    } catch (err) {
      error = errorMessage(err, t('Failed to load order'));
    }
  });

  async function saved(project: Project) {
    try {
      if (order) await setOrderProject(order.id, project.id);
      toast.success(t('Project saved'));
    } catch (err) {
      toast.error(errorMessage(err, t('The order could not be linked to the project')));
    }
    goto(`/time/projects/${project.id}`);
  }
</script>

<svelte:head><title>{t('New Project')} | ERP System</title></svelte:head>

<div class="mx-auto flex max-w-4xl flex-col gap-6 p-6">
  <h1 class="text-2xl font-bold text-gray-900 dark:text-white">{order ? t('New Project for Order {0}', order.orderNumber) : t('New Project')}</h1>
  {#if error}<Alert variant="error">{error}</Alert>{/if}
  {#if order}
    <!-- The price is agreed in the order, so the time is not invoiced as well -->
    <ProjectForm defaults={{ name: order.items[0]?.productName ?? '', clientId: order.clientId, currency: order.currency, billing: 'fixed' }} onsaved={saved} oncancel={() => goto(back)} />
  {:else if !orderId}
    <ProjectForm defaults={{ clientId }} onsaved={saved} oncancel={() => goto(back)} />
  {/if}
</div>
