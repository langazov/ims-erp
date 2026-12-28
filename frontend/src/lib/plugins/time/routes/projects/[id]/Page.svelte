<script lang="ts">
  import { fitTable } from '$lib/shared/actions/fitTable';
  import Link from '$lib/shared/components/display/Link.svelte';
  import { label, t } from '$lib/i18n';
  import { onMount } from 'svelte';
  import { goto, page } from '$lib/router';
  import Alert from '$lib/shared/components/display/Alert.svelte';
  import Badge from '$lib/shared/components/display/Badge.svelte';
  import Button from '$lib/shared/components/forms/Button.svelte';
  import Card from '$lib/shared/components/layout/Card.svelte';
  import ConfirmModal from '$lib/shared/components/layout/ConfirmModal.svelte';
  import { errorMessage } from '$lib/shared/api';
  import { getDocuments, type Document } from '$lib/shared/api/documents';
  import { deleteProject, getProject, getProjectSummary, type Project, type ProjectRecord, type ProjectSummary } from '$lib/shared/api/time';
  import { toast } from '$lib/shared/stores/toast';
  import { loadAll } from '$lib/shared/utils/files';
  import { amounts, canManage, day, duration, money, personName } from '../../../display';
  import { may } from '$lib/shared/stores/permissions';

  const id = $page.params.id;
  const mayOrder = may('order:write');
  const mayInvoice = may('invoice:write');
  const mayBill = may('purchase:write');
  const mayUpload = may('document:write');
  const mayRead = may('document:read');
  let project = $state<Project | null>(null);
  let summary = $state<ProjectSummary | null>(null);
  let documents: Document[] = $state([]);
  let error = $state('');
  let confirming = $state(false);
  let deleting = $state(false);

  const fixed = $derived(project?.billing === 'fixed');
  const tiles = $derived(
    summary
      ? [
          ...(summary.orders ? [{ label: t('Ordered'), value: amounts(summary.ordered), hint: '' }] : []),
          ...(summary.invoices ? [{ label: label('invoiced', 'n'), value: amounts(summary.invoiced), hint: Object.keys(summary.drafts).length ? t('and {0} in drafts', amounts(summary.drafts)) : '' }] : []),
          fixed
            ? { label: t('Value of the time'), value: amounts(summary.time.value), hint: t('Not invoiced, the price is fixed') }
            : { label: t('Time to invoice'), value: amounts(summary.unbilled), hint: '' },
          ...(summary.bills ? [{ label: t('Supplier bills'), value: amounts(summary.costs), hint: t('Approved bills') }] : []),
          ...(summary.balance ? [{ label: t('Invoiced less bills'), value: amounts(summary.balance), hint: t('Salaries are not included') }] : [])
        ]
      : []
  );
  const sections = $derived(
    summary
      ? [
          { title: t('Orders'), path: '/orders/', records: summary.orders, empty: t('No orders for this project') },
          { title: t('Invoices'), path: '/invoices/', records: summary.invoices, empty: t('No invoices for this project') },
          { title: t('Supplier bills'), path: '/bills/', records: summary.bills, empty: t('No bills for this project') }
        ].filter((section): section is typeof section & { records: ProjectRecord[] } => section.records !== null)
      : []
  );
  const colors: Record<string, 'blue' | 'green' | 'red' | 'yellow' | 'gray'> = {
    pending: 'yellow', received: 'yellow', confirmed: 'blue', processing: 'blue', shipped: 'blue', sent: 'blue', issued: 'blue', approved: 'blue', delivered: 'green', paid: 'green', overdue: 'red'
  };

  onMount(async () => {
    try {
      project = await getProject(id);
      if ($canManage) summary = await getProjectSummary(id);
      if ($mayRead) documents = await loadAll((page, pageSize) => getDocuments({ entityType: 'project', entityId: id, page, pageSize }));
    } catch (err) {
      error = errorMessage(err, t('The project could not be loaded'));
    }
  });

  async function remove() {
    deleting = true;
    try {
      await deleteProject(id);
      toast.success(t('Project deleted'));
      goto('/time/projects');
    } catch (err) {
      error = errorMessage(err);
    } finally {
      [deleting, confirming] = [false, false];
    }
  }
</script>

<svelte:head><title>{project?.name ?? t('Project')} | ERP System</title></svelte:head>

<div class="page-container flex flex-col gap-5">
  <Link class="text-sm text-gray-500 hover:text-primary-600" href="/time/projects">{t('← Back to Projects')}</Link>
  {#if error}<Alert variant="error">{error}</Alert>{/if}
  {#if project}
    <div class="flex flex-wrap items-start justify-between gap-4">
      <div>
        <h1 class="flex items-center gap-3 text-2xl font-bold text-gray-900 dark:text-white">{project.name} <Badge variant={project.status === 'active' ? 'green' : 'gray'}>{label(project.status)}</Badge></h1>
        <p class="text-sm text-gray-500 dark:text-gray-400">
          <Link class="text-primary-600 hover:underline" href="/clients/{project.clientId}">{project.clientName}</Link> · {fixed ? t('Fixed price') : t('Paid by the hour')}{project.purchaseOrder ? ` · ${t('Purchase order')} ${project.purchaseOrder}` : ''}
        </p>
      </div>
      <div class="flex flex-wrap gap-2">
        {#if project.status === 'active'}
          {#if $mayOrder}<Button needs={['order:read', 'order:write', 'client:read', 'product:read']} size="sm" variant="secondary" on:click={() => goto(`/orders/new?projectId=${id}`)}>{t('New Order')}</Button>{/if}
          {#if $mayInvoice}<Button needs={['invoice:read', 'invoice:write', 'client:read']} size="sm" variant="secondary" on:click={() => goto(`/invoices/new?projectId=${id}`)}>{t('New Invoice')}</Button>{/if}
          {#if $mayBill}<Button needs={['purchase:read', 'purchase:write']} size="sm" variant="secondary" on:click={() => goto(`/bills/new?projectId=${id}`)}>{t('New Supplier Bill')}</Button>{/if}
          {#if $mayUpload}<Button needs={['document:read', 'document:write']} size="sm" variant="secondary" on:click={() => goto(`/documents/upload?projectId=${id}`)}>{t('Upload Document')}</Button>{/if}
        {/if}
        {#if $canManage}
          {#if $mayInvoice && !fixed}<Button needs={['time:manage', 'invoice:read', 'invoice:write']} size="sm" on:click={() => goto(`/time/billing?projectId=${id}`)}>{t('Invoice Time')}</Button>{/if}
          <Button needs={['time:manage', 'client:read']} size="sm" variant="secondary" on:click={() => goto(`/time/projects/${id}/edit`)}>{t('Edit')}</Button>
          <Button needs="time:manage" size="sm" variant="danger" on:click={() => (confirming = true)}>{t('Delete')}</Button>
        {/if}
      </div>
    </div>
    {#if project.description}<p class="whitespace-pre-line text-gray-700 dark:text-gray-200">{project.description}</p>{/if}

    {#if summary}
      <div class="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-5">
        {#each tiles as tile (tile.label)}
          <div class="rounded-lg border border-gray-200 bg-white p-4 dark:border-gray-700 dark:bg-gray-800">
            <p class="text-xs text-gray-500 dark:text-gray-400">{tile.label}</p>
            <p class="text-lg font-semibold text-gray-900 dark:text-white">{tile.value}</p>
            {#if tile.hint}<p class="text-xs text-gray-500 dark:text-gray-400">{tile.hint}</p>{/if}
          </div>
        {/each}
      </div>
      <p class="-mt-3 text-xs text-gray-500 dark:text-gray-400">{t('All amounts are without VAT.')}</p>
    {/if}

    <div class="grid items-start gap-6 lg:grid-cols-2">
      <Card>
        <div class="mb-3 flex items-center justify-between">
          <h2 class="text-lg font-semibold text-gray-900 dark:text-white">{t('Time and team')}</h2>
          <Link class="text-sm text-primary-600 hover:underline" href="/time/reports?projectId={id}">{t('Statistics')}</Link>
        </div>
        {#if summary}
          <p class="mb-3 text-sm text-gray-700 dark:text-gray-300">{t('{0} hours entered, {1} approved, {2} invoiced', duration(summary.time.minutes), duration(summary.time.approvedMinutes), duration(summary.time.invoicedMinutes))}</p>
        {/if}
        <ul class="divide-y divide-gray-100 text-sm text-gray-700 dark:divide-gray-700 dark:text-gray-300">
          {#each project.members as member (`${member.userId}/${member.positionId}`)}
            <li class="flex justify-between gap-3 py-2"><span>{personName(member.userName)}</span><span>{member.positionName}{member.rate === undefined ? '' : ` · ${t('{0} per hour', money(member.rate, project.currency))}`}</span></li>
          {:else}
            <li class="py-2 text-gray-500">{t('Nobody is on this project yet')}</li>
          {/each}
        </ul>
      </Card>
      {#each sections as section (section.path)}
        <Card>
          <h2 class="mb-3 text-lg font-semibold text-gray-900 dark:text-white">{section.title}</h2>
          <table use:fitTable class="w-full text-sm text-gray-700 dark:text-gray-300">
            <tbody>
              {#each section.records as record (record.id)}
                <tr class="border-t border-gray-100 first:border-0 dark:border-gray-700">
                  <td class="py-2"><Link class="text-primary-600 hover:underline" href="{section.path}{record.id}">{record.number}</Link>{record.name ? ` ${record.name}` : ''}{#if record.type === 'credit_note'}<span class="text-xs text-gray-500"> {t('Credit note')}</span>{/if}</td>
                  <td class="py-2">{day(record.date.slice(0, 10))}</td>
                  <td class="py-2"><Badge variant={colors[record.status] ?? 'gray'}>{label(record.status, record.type === 'credit_note' ? 'n' : 'f')}</Badge></td>
                  <td class="py-2 text-right">{money(record.amount, record.currency)}</td>
                </tr>
              {:else}
                <tr><td class="py-2 text-gray-500">{section.empty}</td></tr>
              {/each}
            </tbody>
          </table>
        </Card>
      {/each}
      {#if $mayRead}
        <Card>
          <h2 class="mb-3 text-lg font-semibold text-gray-900 dark:text-white">{t('Documents')}</h2>
          <ul class="divide-y divide-gray-100 text-sm dark:divide-gray-700">
            {#each documents as document (document.id)}
              <li class="py-2"><Link class="text-primary-600 hover:underline" href="/documents/{document.id}">{document.name}</Link></li>
            {:else}
              <li class="py-2 text-gray-500">{t('No documents for this project')}</li>
            {/each}
          </ul>
        </Card>
      {/if}
    </div>
  {/if}
</div>

<ConfirmModal bind:open={confirming} title={t('Delete Project')} message={t('Delete {0}?', project?.name ?? '')} confirmLabel={t('Delete')} loading={deleting} on:confirm={remove} />
