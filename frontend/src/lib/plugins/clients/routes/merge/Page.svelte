<script lang="ts">
  import { locale, plural, t, value } from '$lib/i18n';
  import { loadAll } from '$lib/shared/utils/files';
  import { errorMessage } from '$lib/shared/api';
  import { getClients, mergeClients } from '$lib/shared/api/clients';
  import { goto } from '$lib/router';
  import { onMount } from 'svelte';
  import Button from '$lib/shared/components/forms/Button.svelte';
  import Input from '$lib/shared/components/forms/Input.svelte';
  import Card from '$lib/shared/components/layout/Card.svelte';
  import Modal from '$lib/shared/components/layout/Modal.svelte';
  import Table from '$lib/shared/components/data/Table.svelte';
  import Badge from '$lib/shared/components/display/Badge.svelte';
  import Spinner from '$lib/shared/components/display/Spinner.svelte';
  import Alert from '$lib/shared/components/display/Alert.svelte';
  import Checkbox from '$lib/shared/components/forms/Checkbox.svelte';

  interface Client {
    id: string;
    name: string;
    email: string;
    phone: string;
    status: string;
    balance: number;
    creditLimit: number;
    createdAt: string;
    orderCount: number;
    invoiceCount: number;
  }

  let clients: Client[] = [];
  let selectedClients: string[] = [];
  let loading = true;
  let error: string | null = null;
  let searchQuery = '';
  let showMergeModal = false;
  let mergeStep = 1;
  let merging = false;
  let masterClientId = '';
  let mergePreview: any = null;

  const statusOptions: Record<string, 'gray' | 'green' | 'yellow' | 'red'> = {
    active: 'green',
    inactive: 'gray',
    suspended: 'red',
    merged: 'yellow'
  };

  const columns = [
    { key: 'select', label: '', sortable: false },
    { key: 'name', label: t('Client Name'), sortable: true },
    { key: 'email', label: t('Email'), sortable: true },
    { key: 'phone', label: t('Phone'), sortable: false },
    { key: 'status', label: t('Status'), sortable: true },
    { key: 'balance', label: t('Balance'), sortable: true },
    { key: 'orders', label: t('Orders'), sortable: true },
    { key: 'created', label: t('Created'), sortable: true }
  ];

  async function loadClients() {
    loading = true;
    error = null;
    try {
      const all = await loadAll((page, pageSize) => getClients({ page, pageSize, sortBy: 'name', sortOrder: 'asc' }));
      clients = all.map((client) => ({ ...client, balance: Number(client.currentBalance), creditLimit: Number(client.creditLimit) }));
    } catch (err) {
      error = errorMessage(err, t('Failed to load clients'));
    } finally {
      loading = false;
    }
  }

  $: visibleClients = clients.filter((c) => `${c.name} ${c.email} ${c.phone}`.toLowerCase().includes(searchQuery.trim().toLowerCase()));

  function toggleClientSelection(clientId: string) {
    if (selectedClients.includes(clientId)) {
      selectedClients = selectedClients.filter(id => id !== clientId);
    } else {
      selectedClients = [...selectedClients, clientId];
    }
  }

  function toggleAllSelection() {
    if (selectedClients.length === clients.length) {
      selectedClients = [];
    } else {
      selectedClients = clients.map(c => c.id);
    }
  }

  function getSelectedClientDetails(): Client[] {
    return clients.filter(c => selectedClients.includes(c.id));
  }

  function openMergeModal() {
    if (selectedClients.length < 2) {
      error = t('Please select at least 2 clients to merge');
      return;
    }
    mergeStep = 1;
    masterClientId = '';
    mergePreview = null;
    showMergeModal = true;
  }

  function selectMasterClient(clientId: string) {
    masterClientId = clientId;
    generateMergePreview();
  }

  function generateMergePreview() {
    const master = clients.find(c => c.id === masterClientId);
    const duplicates = clients.filter(c => selectedClients.includes(c.id) && c.id !== masterClientId);

    if (!master || duplicates.length === 0) return;

    mergePreview = {
      master: {
        ...master,
        mergedBalance: master.balance + duplicates.reduce((sum, d) => sum + d.balance, 0),
        mergedOrders: master.orderCount + duplicates.reduce((sum, d) => sum + d.orderCount, 0),
        mergedInvoices: master.invoiceCount + duplicates.reduce((sum, d) => sum + d.invoiceCount, 0)
      },
      duplicates,
      changes: [
        { field: t('Balance'), from: `$${master.balance.toLocaleString(locale)}`, to: `$${(master.balance + duplicates.reduce((sum, d) => sum + d.balance, 0)).toLocaleString(locale)}` },
        { field: t('Orders'), from: master.orderCount.toString(), to: (master.orderCount + duplicates.reduce((sum, d) => sum + d.orderCount, 0)).toString() },
        { field: t('Invoices'), from: master.invoiceCount.toString(), to: (master.invoiceCount + duplicates.reduce((sum, d) => sum + d.invoiceCount, 0)).toString() }
      ]
    };

    mergeStep = 2;
  }

  async function confirmMerge() {
    merging = true;
    error = null;
    try {
      await mergeClients(masterClientId, selectedClients.filter((id) => id !== masterClientId));
      selectedClients = [];
      masterClientId = '';
      mergePreview = null;
      await loadClients();
    } catch (err) {
      error = errorMessage(err, t('Failed to merge clients'));
    } finally {
      merging = false;
      showMergeModal = false;
      mergeStep = 1;
    }
  }

  function formatCurrency(amount: number): string {
    return new Intl.NumberFormat(locale, { style: 'currency', currency: 'USD' }).format(amount);
  }

  function formatDate(dateString: string): string {
    return new Date(dateString).toLocaleDateString(locale, {
      year: 'numeric',
      month: 'short',
      day: 'numeric'
    });
  }

  onMount(() => {
    loadClients();
  });
</script>

<svelte:head>
  <title>{t('Merge Clients')} | ERP System</title>
</svelte:head>

<div class="page-container">
  <div class="page-header">
    <div class="header-content">
      <h1 class="page-title">{t('Merge Clients')}</h1>
      <p class="page-description">{t('Combine duplicate client records into a single master record')}</p>
    </div>
    <div class="header-actions">
      <Button variant="secondary" on:click={() => goto('/clients')}>
        {t('Back to Clients')}
      </Button>
      <Button
        variant="primary"
        disabled={selectedClients.length < 2}
        on:click={openMergeModal}
      >
        {t('Merge Selected ({0})', selectedClients.length)}
      </Button>
    </div>
  </div>

  {#if error}
    <Alert variant="error" dismissible on:dismiss={() => error = null}>
      {error}
    </Alert>
  {/if}

  <Card>
    <div class="instructions">
      <div class="instruction-item">
        <div class="instruction-number">1</div>
        <div class="instruction-text">{t('Select duplicate client records from the list below')}</div>
      </div>
      <div class="instruction-item">
        <div class="instruction-number">2</div>
        <div class="instruction-text">{t('Choose which record will be the master (primary) client')}</div>
      </div>
      <div class="instruction-item">
        <div class="instruction-number">3</div>
        <div class="instruction-text">{t('Review the merge preview and confirm')}</div>
      </div>
    </div>

    <div class="mb-4 max-w-md">
      <Input id="search" type="search" placeholder={t('Search by name, email or phone')} bind:value={searchQuery} />
    </div>

    {#if selectedClients.length > 0}
      <div class="selection-bar">
        <span>{plural(selectedClients.length, '{0} client selected', '{0} clients selected')}</span>
        <Button variant="ghost" size="sm" on:click={() => selectedClients = []}>
          {t('Clear Selection')}
        </Button>
      </div>
    {/if}

    {#if loading}
      <div class="loading-container">
        <Spinner size="lg" />
        <p>{t('Loading clients...')}</p>
      </div>
    {:else}
      <Table {columns}>
        <tbody>
          {#each visibleClients as client}
            <tr class:selected-row={selectedClients.includes(client.id)}>
              <td>
                <Checkbox
                  id={`select-${client.id}`}
                  checked={selectedClients.includes(client.id)}
                  on:change={() => toggleClientSelection(client.id)}
                />
              </td>
              <td class="font-medium">{client.name}</td>
              <td>{client.email}</td>
              <td>{client.phone}</td>
              <td>
                <Badge variant={statusOptions[client.status] || 'gray'}>
                  {value(client.status)}
                </Badge>
              </td>
              <td class="font-medium">{formatCurrency(client.balance)}</td>
              <td>{client.orderCount}</td>
              <td>{formatDate(client.createdAt)}</td>
            </tr>
          {/each}
        </tbody>
      </Table>
    {/if}
  </Card>
</div>

{#if showMergeModal}
  <Modal open
    title={t('Merge Clients')}
    size="lg"
    on:close={() => { showMergeModal = false; mergeStep = 1; }}
  >
    {#if mergeStep === 1}
      <div class="merge-step">
        <h3>{t('Select Master Client')}</h3>
        <p class="step-description">{t('Choose which client record will be kept as the primary record. All data from other selected clients will be merged into this one.')}</p>

        <div class="client-selection">
          {#each getSelectedClientDetails() as client}
            <button
              class="client-card"
              class:selected={masterClientId === client.id}
              on:click={() => selectMasterClient(client.id)}
            >
              <div class="client-header">
                <div class="client-name">{client.name}</div>
                <Badge variant={statusOptions[client.status] || 'gray'} size="sm">
                  {value(client.status)}
                </Badge>
              </div>
              <div class="client-details">
                <div class="detail-row">
                  <span class="detail-label">{t('Email:')}</span>
                  <span>{client.email}</span>
                </div>
                <div class="detail-row">
                  <span class="detail-label">{t('Phone:')}</span>
                  <span>{client.phone}</span>
                </div>
                <div class="detail-row">
                  <span class="detail-label">{t('Balance:')}</span>
                  <span class="font-medium">{formatCurrency(client.balance)}</span>
                </div>
                <div class="detail-row">
                  <span class="detail-label">{t('Orders:')}</span>
                  <span>{client.orderCount}</span>
                </div>
                <div class="detail-row">
                  <span class="detail-label">{t('Created:')}</span>
                  <span>{formatDate(client.createdAt)}</span>
                </div>
              </div>
              {#if masterClientId === client.id}
                <div class="master-badge">{t('Master')}</div>
              {/if}
            </button>
          {/each}
        </div>
      </div>
    {:else if mergeStep === 2 && mergePreview}
      <div class="merge-step">
        <h3>{t('Review Merge')}</h3>
        <p class="step-description">{t('Review the changes that will be made when merging these client records.')}</p>

        <div class="preview-section">
          <h4>{t('Master Client')}</h4>
          <div class="master-preview">
            <div class="preview-name">{mergePreview.master.name}</div>
            <div class="preview-email">{mergePreview.master.email}</div>
          </div>
        </div>

        <div class="preview-section">
          <h4>{t('Clients to be Merged')}</h4>
          <div class="duplicates-list">
            {#each mergePreview.duplicates as dup}
              <div class="duplicate-item">
                <div>
                  <span class="duplicate-name">{dup.name}</span>
                  <span class="duplicate-email">({dup.email})</span>
                </div>
                <Badge variant="red" size="sm">{t('Will be marked as merged')}</Badge>
              </div>
            {/each}
          </div>
        </div>

        <div class="preview-section">
          <h4>{t('Data Changes')}</h4>
          <div class="changes-table">
            <div class="changes-header">
              <span>{t('Field')}</span>
              <span>{t('Current')}</span>
              <span>{t('After Merge')}</span>
            </div>
            {#each mergePreview.changes as change}
              <div class="changes-row">
                <span class="font-medium">{change.field}</span>
                <span>{change.from}</span>
                <span class="font-medium text-blue-600">{change.to}</span>
              </div>
            {/each}
          </div>
        </div>

        <div class="warning-box">
          <svg class="w-5 h-5" fill="none" stroke="currentColor" viewBox="0 0 24 24">
            <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M12 9v2m0 4h.01m-6.938 4h13.856c1.54 0 2.502-1.667 1.732-3L13.732 4c-.77-1.333-2.694-1.333-3.464 0L3.34 16c-.77 1.333.192 3 1.732 3z" />
          </svg>
          <div>
            <strong>{t('This action cannot be undone.')}</strong>
            <p>{t('The duplicate client records will be marked as "merged" and will no longer be accessible independently.')}</p>
          </div>
        </div>
      </div>
    {/if}

    <div class="modal-actions">
      <Button variant="secondary" on:click={() => { showMergeModal = false; mergeStep = 1; }}>
        {t('Cancel')}
      </Button>
      {#if mergeStep === 2}
        <Button variant="secondary" on:click={() => mergeStep = 1}>
          {t('Back')}
        </Button>
        <Button variant="primary" disabled={merging} on:click={confirmMerge}>
          {t('Confirm Merge')}
        </Button>
      {:else}
        <Button variant="primary" disabled={!masterClientId} on:click={generateMergePreview}>
          {t('Continue')}
        </Button>
      {/if}
    </div>
  </Modal>
{/if}

<style>
  .page-container {
    padding: 1.5rem;
    max-width: 1400px;
    margin: 0 auto;
  }

  .page-header {
    display: flex;
    justify-content: space-between;
    align-items: flex-start;
    margin-bottom: 1.5rem;
  }

  .page-title {
    font-size: 1.875rem;
    font-weight: 700;
    color: var(--color-gray-900);
    margin: 0;
  }

  .page-description {
    color: var(--color-gray-500);
    margin-top: 0.25rem;
  }

  .header-actions {
    display: flex;
    gap: 0.75rem;
  }

  .instructions {
    display: flex;
    gap: 2rem;
    margin-bottom: 1.5rem;
    padding: 1rem;
    background-color: var(--color-gray-50);
    border-radius: 0.5rem;
  }

  .instruction-item {
    display: flex;
    align-items: center;
    gap: 0.75rem;
  }

  .instruction-number {
    width: 24px;
    height: 24px;
    display: flex;
    align-items: center;
    justify-content: center;
    background-color: var(--color-primary-600);
    color: white;
    border-radius: 50%;
    font-size: 0.75rem;
    font-weight: 600;
  }

  .instruction-text {
    font-size: 0.875rem;
    color: var(--color-gray-600);
  }

  .selection-bar {
    display: flex;
    justify-content: space-between;
    align-items: center;
    padding: 0.75rem 1rem;
    background-color: var(--color-primary-50);
    border-radius: 0.375rem;
    margin-bottom: 1rem;
    font-size: 0.875rem;
    color: var(--color-primary-700);
  }

  .loading-container {
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    padding: 3rem;
    gap: 1rem;
    color: var(--color-gray-500);
  }

  .selected-row {
    background-color: var(--color-primary-50);
  }

  .merge-step h3 {
    font-size: 1.125rem;
    font-weight: 600;
    margin-bottom: 0.5rem;
  }

  .step-description {
    color: var(--color-gray-500);
    margin-bottom: 1.5rem;
  }

  .client-selection {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(280px, 1fr));
    gap: 1rem;
  }

  .client-card {
    position: relative;
    padding: 1rem;
    border: 2px solid var(--color-gray-200);
    border-radius: 0.5rem;
    background: white;
    text-align: left;
    cursor: pointer;
    transition: all 0.2s;
  }

  .client-card:hover {
    border-color: var(--color-primary-300);
  }

  .client-card.selected {
    border-color: var(--color-primary-500);
    background-color: var(--color-primary-50);
  }

  .client-header {
    display: flex;
    justify-content: space-between;
    align-items: center;
    margin-bottom: 0.75rem;
  }

  .client-name {
    font-weight: 600;
    color: var(--color-gray-900);
  }

  .client-details {
    display: flex;
    flex-direction: column;
    gap: 0.25rem;
  }

  .detail-row {
    display: flex;
    gap: 0.5rem;
    font-size: 0.875rem;
  }

  .detail-label {
    color: var(--color-gray-500);
    min-width: 70px;
  }

  .master-badge {
    position: absolute;
    top: -8px;
    right: 12px;
    padding: 0.125rem 0.5rem;
    background-color: var(--color-primary-600);
    color: white;
    font-size: 0.625rem;
    font-weight: 600;
    text-transform: uppercase;
    border-radius: 0.25rem;
  }

  .preview-section {
    margin-bottom: 1.5rem;
  }

  .preview-section h4 {
    font-size: 0.875rem;
    font-weight: 600;
    color: var(--color-gray-500);
    margin-bottom: 0.75rem;
  }

  .master-preview {
    padding: 1rem;
    background-color: var(--color-gray-50);
    border-radius: 0.375rem;
  }

  .preview-name {
    font-weight: 600;
    color: var(--color-gray-900);
  }

  .preview-email {
    font-size: 0.875rem;
    color: var(--color-gray-500);
  }

  .duplicates-list {
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
  }

  .duplicate-item {
    display: flex;
    justify-content: space-between;
    align-items: center;
    padding: 0.75rem;
    background-color: var(--color-gray-50);
    border-radius: 0.375rem;
    font-size: 0.875rem;
  }

  .duplicate-name {
    font-weight: 500;
  }

  .duplicate-email {
    color: var(--color-gray-500);
    margin-left: 0.5rem;
  }

  .changes-table {
    border: 1px solid var(--color-gray-200);
    border-radius: 0.375rem;
    overflow: hidden;
  }

  .changes-header {
    display: grid;
    grid-template-columns: 1fr 1fr 1fr;
    padding: 0.75rem;
    background-color: var(--color-gray-50);
    font-size: 0.75rem;
    font-weight: 600;
    color: var(--color-gray-500);
    text-transform: uppercase;
  }

  .changes-row {
    display: grid;
    grid-template-columns: 1fr 1fr 1fr;
    padding: 0.75rem;
    border-top: 1px solid var(--color-gray-100);
    font-size: 0.875rem;
  }

  .warning-box {
    display: flex;
    gap: 0.75rem;
    padding: 1rem;
    background-color: var(--color-yellow-50);
    border: 1px solid var(--color-yellow-200);
    border-radius: 0.375rem;
    color: var(--color-yellow-800);
    font-size: 0.875rem;
  }

  .warning-box svg {
    flex-shrink: 0;
    color: var(--color-yellow-500);
  }

  .warning-box p {
    margin: 0.25rem 0 0 0;
    color: var(--color-yellow-700);
  }

  .modal-actions {
    display: flex;
    justify-content: flex-end;
    gap: 0.75rem;
    margin-top: 1.5rem;
    padding-top: 1rem;
    border-top: 1px solid var(--color-gray-200);
  }
</style>
