<script lang="ts">
  import { fitTable } from '$lib/shared/actions/fitTable';
  import { label, t } from '$lib/i18n';
  import { onMount } from 'svelte';
  import { goto, page } from '$lib/router';
  import Button from '$lib/shared/components/forms/Button.svelte';
  import Input from '$lib/shared/components/forms/Input.svelte';
  import Card from '$lib/shared/components/layout/Card.svelte';
  import Modal from '$lib/shared/components/layout/Modal.svelte';
  import Alert from '$lib/shared/components/display/Alert.svelte';
  import Badge from '$lib/shared/components/display/Badge.svelte';
  import Spinner from '$lib/shared/components/display/Spinner.svelte';
  import { errorMessage } from '$lib/shared/api';
  import { cancelOperation, completeOperation, getOperation, startOperation, type WarehouseOperation } from '$lib/shared/api/warehouse';
  import { toast } from '$lib/shared/stores/toast';
  import { formatDateTime } from '$lib/shared/utils/helpers';
  import { quantityHint, quantityProblem, statusVariant, typeLabels } from '$lib/plugins/warehouse/operations';

  const warehouseId = $page.params.id;
  const operationId = $page.params.operationId;

  let operation: WarehouseOperation | null = null;
  let quantities: Record<string, string | number> = {};
  let errors: Record<string, string> = {};
  let loading = true;
  let working = false;
  let error = '';
  let showCancelModal = false;

  function show(loaded: WarehouseOperation) {
    operation = loaded;
    quantities = Object.fromEntries(loaded.items.map((item) => [item.id, String(item.expectedQty)]));
  }

  async function run(action: () => Promise<WarehouseOperation>, done: string) {
    working = true;
    error = '';
    try {
      show(await action());
      if (done) toast.success(done);
    } catch (err) {
      error = errorMessage(err, t('The operation could not be changed'));
    } finally {
      showCancelModal = false;
      working = false;
    }
  }

  function complete() {
    if (!operation) return;
    const { type, items } = operation;
    errors = {};
    const actual = items.map((item) => {
      const text = String(quantities[item.id] ?? '').trim();
      const quantity = text === '' ? NaN : Number(text);
      // 0 is fine here: the item was not there.
      const problem = quantity === 0 ? '' : quantityProblem(type, quantity);
      if (problem) errors[item.id] = problem;
      return { id: item.id, actualQty: quantity };
    });
    if (Object.keys(errors).length === 0) run(() => completeOperation(warehouseId, operationId, actual), t('Operation completed, stock updated'));
  }

  onMount(async () => {
    try {
      show(await getOperation(warehouseId, operationId));
    } catch (err) {
      error = errorMessage(err, t('Failed to load operation'));
    } finally {
      loading = false;
    }
  });
</script>

<svelte:head>
  <title>{operation?.reference ?? t('Operation')} | ERP System</title>
</svelte:head>

<div class="page-container flex flex-col gap-5">
  <Button variant="ghost" on:click={() => goto(`/warehouse/${warehouseId}/operations`)}>{t('← Back to Operations')}</Button>

  {#if error}
    <Alert variant="error">{error}</Alert>
  {/if}

  {#if loading}
    <div class="flex justify-center p-12"><Spinner size="lg" /></div>
  {:else if operation}
    <div class="flex flex-wrap items-start justify-between gap-4">
      <div>
        <h1 class="page-title">{typeLabels[operation.type]} {operation.reference}</h1>
        <div class="mt-2"><Badge variant={statusVariant(operation.status)}>{operation.status.replace('_', ' ')}</Badge></div>
      </div>
      <div class="flex gap-2">
        {#if operation.status === 'pending' || operation.status === 'in_progress'}
          <Button variant="secondary" on:click={() => (showCancelModal = true)} disabled={working}>{t('Cancel Operation')}</Button>
        {/if}
        {#if operation.status === 'pending'}
          <Button needs="warehouse:write" on:click={() => run(() => startOperation(warehouseId, operationId), 'Operation started')} loading={working}>{t('Start')}</Button>
        {:else if operation.status === 'in_progress'}
          <Button needs="warehouse:write" on:click={complete} loading={working}>{t('Complete')}</Button>
        {/if}
      </div>
    </div>

    <Card>
      <dl class="grid grid-cols-2 md:grid-cols-4 gap-4 text-sm">
        <div><dt class="text-gray-500">{t('Created')}</dt><dd>{formatDateTime(operation.createdAt)}</dd></div>
        <div><dt class="text-gray-500">{t('Created by')}</dt><dd>{operation.createdByName || '-'}</dd></div>
        <div><dt class="text-gray-500">{t('Started')}</dt><dd>{operation.startedAt ? formatDateTime(operation.startedAt) : '-'}</dd></div>
        <div><dt class="text-gray-500">{label('completed', 'f')}</dt><dd>{operation.completedAt ? formatDateTime(operation.completedAt) : '-'}</dd></div>
        {#if operation.toWarehouseId}
          <div><dt class="text-gray-500">{t('To warehouse')}</dt><dd>{operation.toWarehouseName}</dd></div>
        {/if}
        {#if operation.notes}
          <div class="col-span-2"><dt class="text-gray-500">{t('Notes')}</dt><dd class="whitespace-pre-wrap">{operation.notes}</dd></div>
        {/if}
      </dl>
    </Card>

    <Card>
      <h2 class="text-lg font-semibold text-gray-900 dark:text-white">{t('Items')}</h2>
      <p class="mb-4 text-sm text-gray-500">{quantityHint(operation.type)}</p>
      <div class="overflow-x-auto">
        <table use:fitTable class="w-full text-sm">
          <thead>
            <tr class="border-b border-gray-200 dark:border-gray-700 text-left text-gray-500">
              <th class="py-2 pr-4 font-medium">{t('Product')}</th>
              <th class="py-2 pr-4 font-medium">{t('SKU')}</th>
              <th class="py-2 pr-4 font-medium">{t('Location')}</th>
              <th class="py-2 pr-4 font-medium text-right">{t('Planned')}</th>
              <th class="py-2 font-medium text-right">{t('Done')}</th>
            </tr>
          </thead>
          <tbody>
            {#each operation.items as item (item.id)}
              <tr class="border-b border-gray-100 dark:border-gray-800">
                <td class="py-3 pr-4">{item.productName}</td>
                <td class="py-3 pr-4 font-mono">{item.sku}</td>
                <td class="py-3 pr-4">{item.locationCode || '-'}</td>
                <td class="py-3 pr-4 text-right">{item.expectedQty}</td>
                <td class="py-3 text-right">
                  {#if operation.status === 'in_progress'}
                    <div class="ml-auto w-32">
                      <Input id="done-{item.id}" type="number" step="1" bind:value={quantities[item.id]} error={errors[item.id]} disabled={working} />
                    </div>
                  {:else}
                    {operation.status === 'completed' ? item.actualQty : '-'}
                  {/if}
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    </Card>
  {/if}
</div>

<Modal bind:open={showCancelModal} title={t('Cancel Operation')} size="sm">
  <p>{t('Cancel this operation? It cannot be started again. The stock does not change.')}</p>
  <svelte:fragment slot="footer" let:close>
    <Button variant="secondary" on:click={close} disabled={working}>{t('Keep')}</Button>
    <Button variant="danger" on:click={() => run(() => cancelOperation(warehouseId, operationId), 'Operation cancelled')} loading={working}>{t('Cancel Operation')}</Button>
  </svelte:fragment>
</Modal>
