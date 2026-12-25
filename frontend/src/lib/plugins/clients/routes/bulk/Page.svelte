<script lang="ts">
  import { loadAll, saveFile, toCsv } from '$lib/shared/utils/files';
  import { errorMessage } from '$lib/shared/api';
  import { getClients, setClientStatuses, type ClientStatus } from '$lib/shared/api/clients';
  import { goto } from '$lib/router';
  import { onMount } from 'svelte';
  import Button from '$lib/shared/components/forms/Button.svelte';
  import Select from '$lib/shared/components/forms/Select.svelte';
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
  }

  let clients: Client[] = [];
  let selectedClients: string[] = [];
  let loading = true;
  let processing = false;
  let error: string | null = null;
  let successMessage: string | null = null;
  let showStatusModal = false;
  let showExportModal = false;
  let newStatus = '';
  let exportFormat = 'csv';
  let searchQuery = '';
  let statusFilter = '';

  const statusOptions = [
    { value: '', label: 'All Statuses' },
    { value: 'active', label: 'Active' },
    { value: 'inactive', label: 'Inactive' },
    { value: 'suspended', label: 'Suspended' }
  ];

  const newStatusOptions = [
    { value: '', label: 'Select Status' },
    { value: 'active', label: 'Active' },
    { value: 'inactive', label: 'Inactive' },
    { value: 'suspended', label: 'Suspended' }
  ];

  const statusColors: Record<string, 'green' | 'gray' | 'yellow' | 'red'> = {
    active: 'green',
    inactive: 'gray',
    suspended: 'red',
    merged: 'yellow'
  };

  const columns = [
    { key: 'select', label: '', sortable: false },
    { key: 'name', label: 'Client Name', sortable: true },
    { key: 'email', label: 'Email', sortable: true },
    { key: 'phone', label: 'Phone', sortable: false },
    { key: 'status', label: 'Status', sortable: true },
    { key: 'balance', label: 'Balance', sortable: true },
    { key: 'created', label: 'Created', sortable: true }
  ];

  async function loadClients() {
    loading = true;
    error = null;
    try {
      const all = await loadAll((page, pageSize) => getClients({ page, pageSize, sortBy: 'name', sortOrder: 'asc' }));
      clients = all.map((client) => ({ ...client, balance: Number(client.currentBalance), creditLimit: Number(client.creditLimit) }));
    } catch (err) {
      error = errorMessage(err, 'Failed to load clients');
    } finally {
      loading = false;
    }
  }

  function toggleClientSelection(clientId: string) {
    if (selectedClients.includes(clientId)) {
      selectedClients = selectedClients.filter(id => id !== clientId);
    } else {
      selectedClients = [...selectedClients, clientId];
    }
  }

  function toggleAllSelection() {
    if (selectedClients.length === filteredClients.length) {
      selectedClients = [];
    } else {
      selectedClients = filteredClients.map(c => c.id);
    }
  }

  $: filteredClients = clients.filter(c => {
    if (statusFilter && c.status !== statusFilter) return false;
    if (searchQuery) {
      const query = searchQuery.toLowerCase();
      return c.name.toLowerCase().includes(query) || 
             c.email.toLowerCase().includes(query) ||
             c.phone.includes(query);
    }
    return true;
  });

  function openStatusModal() {
    if (selectedClients.length === 0) {
      error = 'Please select at least one client';
      return;
    }
    newStatus = '';
    showStatusModal = true;
  }

  async function handleBulkStatusUpdate() {
    if (!newStatus) {
      error = 'Please select a status';
      return;
    }
    processing = true;
    error = null;
    try {
      const { updated } = await setClientStatuses(selectedClients, newStatus as ClientStatus);
      successMessage = `Updated ${updated} client${updated === 1 ? '' : 's'} to ${newStatus}`;
      showStatusModal = false;
      selectedClients = [];
      await loadClients();
    } catch (err) {
      showStatusModal = false;
      error = errorMessage(err, 'Failed to update status');
    } finally {
      processing = false;
    }
  }

  function openExportModal() {
    exportFormat = 'csv';
    showExportModal = true;
  }

  function handleExport() {
    const clientsToExport = selectedClients.length > 0 ? clients.filter((c) => selectedClients.includes(c.id)) : filteredClients;
    const rows = [
      ['ID', 'Name', 'Email', 'Phone', 'Status', 'Balance', 'Credit Limit', 'Created'],
      ...clientsToExport.map((c) => [c.id, c.name, c.email, c.phone, c.status, c.balance, c.creditLimit, c.createdAt])
    ];
    saveFile(`clients-export-${new Date().toISOString().split('T')[0]}.${exportFormat}`, toCsv(rows, exportFormat === 'csv' ? ',' : '\t'));
    successMessage = `Exported ${clientsToExport.length} client${clientsToExport.length === 1 ? '' : 's'}`;
    showExportModal = false;
  }

  function formatCurrency(amount: number): string {
    return new Intl.NumberFormat('en-US', { style: 'currency', currency: 'USD' }).format(amount);
  }

  function formatDate(dateString: string): string {
    return new Date(dateString).toLocaleDateString('en-US', {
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
  <title>Bulk Operations | ERP System</title>
</svelte:head>

<div class="page-container">
  <div class="page-header">
    <div class="header-content">
      <h1 class="page-title">Bulk Operations</h1>
      <p class="page-description">Perform batch operations on multiple clients</p>
    </div>
    <div class="header-actions">
      <Button variant="secondary" on:click={() => goto('/clients')}>
        Back to Clients
      </Button>
    </div>
  </div>

  {#if error}
    <Alert variant="error" dismissible on:dismiss={() => error = null}>
      {error}
    </Alert>
  {/if}

  {#if successMessage}
    <Alert variant="success" dismissible on:dismiss={() => successMessage = null}>
      {successMessage}
    </Alert>
  {/if}

  <Card>
    <div class="toolbar">
      <div class="toolbar-left">
        <input
          type="text"
          class="search-input"
          placeholder="Search clients..."
          bind:value={searchQuery}
        />
        <Select
          id="statusFilter"
          label=""
          options={statusOptions}
          bind:value={statusFilter}
        />
      </div>
      <div class="toolbar-right">
        <Button variant="secondary" on:click={openExportModal}>
          <svg class="w-4 h-4 mr-2" fill="none" stroke="currentColor" viewBox="0 0 24 24">
            <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M4 16v1a3 3 0 003 3h10a3 3 0 003-3v-1m-4-4l-4 4m0 0l-4-4m4 4V4" />
          </svg>
          Export
        </Button>
        <Button 
          variant="secondary" 
          disabled={selectedClients.length === 0}
          on:click={openStatusModal}
        >
          <svg class="w-4 h-4 mr-2" fill="none" stroke="currentColor" viewBox="0 0 24 24">
            <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M4 4v5h.582m15.356 2A8.001 8.001 0 004.582 9m0 0H9m11 11v-5h-.581m0 0a8.003 8.003 0 01-15.357-2m15.357 2H15" />
          </svg>
          Update Status
        </Button>
      </div>
    </div>

    {#if selectedClients.length > 0}
      <div class="selection-bar">
        <span>{selectedClients.length} client{selectedClients.length > 1 ? 's' : ''} selected</span>
        <Button variant="ghost" size="sm" on:click={() => selectedClients = []}>
          Clear Selection
        </Button>
      </div>
    {/if}

    {#if loading}
      <div class="loading-container">
        <Spinner size="lg" />
        <p>Loading clients...</p>
      </div>
    {:else}
      <Table {columns}>
        <thead>
          <tr>
            <th>
              <Checkbox
                id="selectAll"
                checked={selectedClients.length === filteredClients.length && filteredClients.length > 0}
                on:change={toggleAllSelection}
              />
            </th>
            <th>Client Name</th>
            <th>Email</th>
            <th>Phone</th>
            <th>Status</th>
            <th>Balance</th>
            <th>Created</th>
          </tr>
        </thead>
        <tbody>
          {#each filteredClients as client}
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
                <Badge variant={statusColors[client.status] || 'gray'}>
                  {client.status}
                </Badge>
              </td>
              <td class="font-medium">{formatCurrency(client.balance)}</td>
              <td>{formatDate(client.createdAt)}</td>
            </tr>
          {/each}
        </tbody>
      </Table>
      
      <div class="table-footer">
        <span class="footer-text">
          Showing {filteredClients.length} of {clients.length} clients
        </span>
      </div>
    {/if}
  </Card>
</div>

{#if showStatusModal}
  <Modal open title="Update Client Status" size="sm" on:close={() => showStatusModal = false}>
    <div class="modal-content">
      <p class="modal-description">
        You are about to update the status of <strong>{selectedClients.length}</strong> client{selectedClients.length > 1 ? 's' : ''}.
      </p>
      
      <div class="form-group">
        <label class="form-label">New Status</label>
        <Select
          id="newStatus"
          label=""
          options={newStatusOptions}
          bind:value={newStatus}
        />
      </div>
      
      <div class="selected-clients">
        <p class="clients-label">Selected clients:</p>
        <ul class="clients-list">
          {#each clients.filter(c => selectedClients.includes(c.id)).slice(0, 5) as client}
            <li>{client.name}</li>
          {/each}
          {#if selectedClients.length > 5}
            <li class="more-text">...and {selectedClients.length - 5} more</li>
          {/if}
        </ul>
      </div>
    </div>
    
    <div class="modal-actions">
      <Button variant="secondary" on:click={() => showStatusModal = false}>
        Cancel
      </Button>
      <Button variant="primary" disabled={processing || !newStatus} on:click={handleBulkStatusUpdate}>
        {processing ? 'Updating...' : 'Update Status'}
      </Button>
    </div>
  </Modal>
{/if}

{#if showExportModal}
  <Modal open title="Export Clients" size="sm" on:close={() => showExportModal = false}>
    <div class="modal-content">
      <div class="form-group">
        <label class="form-label">Export Format</label>
        <div class="format-options">
          <label class="format-option">
            <input type="radio" name="format" value="csv" bind:group={exportFormat} />
            <span class="format-label">CSV</span>
            <span class="format-desc">Comma-separated values</span>
          </label>
          <label class="format-option">
            <input type="radio" name="format" value="tsv" bind:group={exportFormat} />
            <span class="format-label">TSV</span>
            <span class="format-desc">Tab-separated values</span>
          </label>
        </div>
      </div>
      
      <div class="export-info">
        <p>
          {#if selectedClients.length > 0}
            Exporting {selectedClients.length} selected client{selectedClients.length > 1 ? 's' : ''}
          {:else}
            Exporting {filteredClients.length} client{filteredClients.length > 1 ? 's' : ''} (filtered view)
          {/if}
        </p>
      </div>
      
    </div>
    
    <div class="modal-actions">
      <Button variant="secondary" on:click={() => showExportModal = false} disabled={processing}>
        Cancel
      </Button>
      <Button variant="primary" disabled={processing} on:click={handleExport}>
        Export
      </Button>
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

  .toolbar {
    display: flex;
    justify-content: space-between;
    align-items: flex-end;
    gap: 1rem;
    margin-bottom: 1rem;
    flex-wrap: wrap;
  }

  .toolbar-left {
    display: flex;
    gap: 0.75rem;
    align-items: flex-end;
  }

  .toolbar-right {
    display: flex;
    gap: 0.5rem;
  }

  .search-input {
    padding: 0.5rem 0.75rem;
    border: 1px solid var(--color-gray-300);
    border-radius: 0.375rem;
    font-size: 0.875rem;
    min-width: 250px;
  }

  .search-input:focus {
    outline: none;
    border-color: var(--color-primary-500);
    box-shadow: 0 0 0 3px var(--color-primary-100);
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

  .table-footer {
    padding: 0.75rem 1rem;
    border-top: 1px solid var(--color-gray-200);
    background-color: var(--color-gray-50);
    border-radius: 0 0 0.5rem 0.5rem;
  }

  .footer-text {
    font-size: 0.875rem;
    color: var(--color-gray-500);
  }

  .modal-content {
    padding: 0.5rem 0;
  }

  .modal-description {
    margin-bottom: 1rem;
    color: var(--color-gray-600);
  }

  .form-group {
    margin-bottom: 1rem;
  }

  .form-label {
    display: block;
    font-size: 0.875rem;
    font-weight: 500;
    color: var(--color-gray-700);
    margin-bottom: 0.5rem;
  }

  .format-options {
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
  }

  .format-option {
    display: grid;
    grid-template-columns: 20px 60px 1fr;
    align-items: center;
    gap: 0.75rem;
    padding: 0.75rem;
    border: 1px solid var(--color-gray-200);
    border-radius: 0.375rem;
    cursor: pointer;
  }

  .format-option:hover {
    background-color: var(--color-gray-50);
  }

  .format-option input {
    margin: 0;
  }

  .format-label {
    font-weight: 500;
  }

  .format-desc {
    font-size: 0.75rem;
    color: var(--color-gray-500);
  }

  .selected-clients {
    padding: 0.75rem;
    background-color: var(--color-gray-50);
    border-radius: 0.375rem;
  }

  .clients-label {
    font-size: 0.75rem;
    color: var(--color-gray-500);
    margin-bottom: 0.5rem;
  }

  .clients-list {
    margin: 0;
    padding-left: 1rem;
    font-size: 0.875rem;
  }

  .clients-list li {
    margin-bottom: 0.25rem;
  }

  .more-text {
    color: var(--color-gray-500);
    font-style: italic;
  }

  .export-info {
    padding: 0.75rem;
    background-color: var(--color-blue-50);
    border-radius: 0.375rem;
    font-size: 0.875rem;
    color: var(--color-blue-700);
  }

  .progress-section {
    margin-top: 1rem;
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
