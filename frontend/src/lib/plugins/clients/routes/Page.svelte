<script lang="ts">
  import { locale, t, value } from '$lib/i18n';
  import { goto } from '$lib/router';
  import { onMount } from 'svelte';
  import Button from '$lib/shared/components/forms/Button.svelte';
  import { toast } from '$lib/shared/stores/toast';
  import { errorMessage } from '$lib/shared/api';
  import Input from '$lib/shared/components/forms/Input.svelte';
  import Select from '$lib/shared/components/forms/Select.svelte';
  import Card from '$lib/shared/components/layout/Card.svelte';
  import Table from '$lib/shared/components/data/Table.svelte';
  import Badge from '$lib/shared/components/display/Badge.svelte';
  import Spinner from '$lib/shared/components/display/Spinner.svelte';
  import { clientsStore } from '../stores';
  import type { Client, ClientStatus } from '$lib/shared/api/clients';

  let searchQuery = '';
  let statusFilter: ClientStatus | '' = '';
  let page = 1;

  const statusOptions = [
    { value: '', label: t('All Statuses') },
    { value: 'active', label: t('Active') },
    { value: 'inactive', label: t('Inactive') },
    { value: 'suspended', label: t('Suspended') },
    { value: 'merged', label: t('Merged') }
  ];

  const columns = [
    { key: 'code', label: t('Code'), sortable: true },
    { key: 'name', label: t('Name'), sortable: true },
    { key: 'email', label: t('Email'), sortable: true },
    { key: 'phone', label: t('Phone'), sortable: false },
    { key: 'status', label: t('Status'), sortable: true },
    { key: 'creditLimit', label: t('Credit Limit'), sortable: true },
    { key: 'actions', label: t('Actions'), sortable: false }
  ];

  function getStatusBadgeVariant(status: ClientStatus): 'gray' | 'green' | 'yellow' | 'red' {
    switch (status) {
      case 'active': return 'green';
      case 'inactive': return 'gray';
      case 'suspended': return 'red';
      case 'merged': return 'yellow';
      default: return 'gray';
    }
  }

  function formatCurrency(value: number): string {
    return new Intl.NumberFormat(locale, {
      style: 'currency',
      currency: 'USD'
    }).format(value);
  }

  async function handleSearch() {
    await clientsStore.loadClients({
      search: searchQuery || undefined,
      status: statusFilter || undefined,
      page
    });
  }

  function handleRowClick(client: Client) {
    goto(`/clients/${client.id}`);
  }

  function handleEdit(client: Client, event: Event) {
    event.stopPropagation();
    goto(`/clients/${client.id}/edit`);
  }

  async function handleDelete(client: Client, event: Event) {
    event.stopPropagation();
    if (confirm(t('Are you sure you want to delete {0}?', client.name))) {
      try {
        await clientsStore.deleteClient(client.id);
      } catch (error) {
        toast.error(errorMessage(error, t('The client could not be deleted')));
        handleSearch(); // the failed change replaced the list with an error
      }
    }
  }

  function handlePageChange(newPage: number) {
    page = newPage;
    handleSearch();
  }

  onMount(() => {
    handleSearch();
  });
</script>

<svelte:head>
  <title>{t('Clients')} | ERP System</title>
</svelte:head>

<div class="page-container">
  <div class="page-header">
    <div class="header-content">
      <h1 class="page-title">{t('Clients')}</h1>
      <p class="page-description">{t('Manage your customer relationships')}</p>
    </div>
    <div class="header-actions">
      <Button needs="client:write" variant="primary" on:click={() => goto('/clients/new')}>
        {t('Add Client')}
      </Button>
    </div>
  </div>

  <Card>
    <div class="filters">
      <div class="filter-row">
          <div class="filter-item search-filter">
          <Input
            id="search"
            label={t('Search')}
            type="search"
            placeholder={t('Search clients...')}
            bind:value={searchQuery}
            on:keydown={(e) => e.key === 'Enter' && handleSearch()}
          />
        </div>
        <div class="filter-item">
          <Select
            id="status"
            label={t('Status')}
            options={statusOptions}
            bind:value={statusFilter}
            on:change={() => handleSearch()}
          />
        </div>
        <div class="filter-item">
          <Button variant="secondary" on:click={handleSearch}>
            {t('Search')}
          </Button>
        </div>
      </div>
    </div>

    {#if $clientsStore.loading}
      <div class="loading-container">
        <Spinner size="lg" />
        <p>{t('Loading clients...')}</p>
      </div>
    {:else if $clientsStore.error}
      <div class="error-container">
        <p class="error-message">{$clientsStore.error}</p>
        <Button variant="secondary" on:click={handleSearch}>
          {t('Retry')}
        </Button>
      </div>
    {:else if $clientsStore.clients.length === 0}
      <div class="empty-container">
        <p>{t('No clients found')}</p>
        <Button needs="client:write" variant="primary" on:click={() => goto('/clients/new')}>
          {t('Add Your First Client')}
        </Button>
      </div>
    {:else}
      <Table {columns}>
        <tbody>
          {#each $clientsStore.clients as client}
            <tr on:click={() => handleRowClick(client)} class="clickable-row">
              <td>{client.code}</td>
              <td>{client.name}</td>
              <td>{client.email}</td>
              <td>{client.phone || '-'}</td>
              <td>
                <Badge variant={getStatusBadgeVariant(client.status)}>
                  {value(client.status)}
                </Badge>
              </td>
              <td>{formatCurrency(client.creditLimit)}</td>
              <td>
                <div class="actions-cell">
                  <Button needs="client:write" variant="ghost" size="sm" on:click={(e) => handleEdit(client, e)}>
                    {t('Edit')}
                  </Button>
                  <Button needs="client:delete" variant="ghost" size="sm" on:click={(e) => handleDelete(client, e)}>
                    {t('Delete')}
                  </Button>
                </div>
              </td>
            </tr>
          {/each}
        </tbody>
      </Table>

      {#if $clientsStore.pagination.totalPages > 1}
        <div class="pagination">
          <Button
            variant="secondary"
            size="sm"
            disabled={page <= 1}
            on:click={() => handlePageChange(page - 1)}
          >
            {t('Previous')}
          </Button>
          <span class="pagination-info">
            {t('Page {0} of {1}', page, $clientsStore.pagination.totalPages)}
          </span>
          <Button
            variant="secondary"
            size="sm"
            disabled={page >= $clientsStore.pagination.totalPages}
            on:click={() => handlePageChange(page + 1)}
          >
            {t('Next')}
          </Button>
        </div>
      {/if}
    {/if}
  </Card>
</div>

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

  .filters {
    margin-bottom: 1rem;
  }

  .filter-row {
    display: flex;
    gap: 0.75rem;
    flex-wrap: wrap;
  }

  .filter-item {
    flex: 1;
    min-width: 200px;
  }

  .search-filter {
    flex: 2;
    min-width: 300px;
  }

  .loading-container,
  .error-container,
  .empty-container {
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    padding: 3rem;
    gap: 1rem;
    color: var(--color-gray-500);
  }

  .error-message {
    color: var(--color-red-600);
  }

  .clickable-row {
    cursor: pointer;
  }

  .clickable-row:hover {
    background-color: var(--color-gray-50);
  }

  .actions-cell {
    display: flex;
    gap: 0.5rem;
  }

  .pagination {
    display: flex;
    align-items: center;
    justify-content: center;
    gap: 1rem;
    margin-top: 1rem;
    padding-top: 1rem;
    border-top: 1px solid var(--color-gray-200);
  }

  .pagination-info {
    color: var(--color-gray-600);
    font-size: 0.875rem;
  }
</style>
