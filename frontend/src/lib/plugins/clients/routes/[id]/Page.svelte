<script lang="ts">
  import { can } from '$lib/shared/stores/permissions';
  import Link from '$lib/shared/components/display/Link.svelte';
  import { locale, t, value } from '$lib/i18n';
  import { onMount } from 'svelte';
  import { page } from '$lib/router';
  import { goto } from '$lib/router';
  import Button from '$lib/shared/components/forms/Button.svelte';
  import { toast } from '$lib/shared/stores/toast';
  import { errorMessage } from '$lib/shared/api';
  import Input from '$lib/shared/components/forms/Input.svelte';
  import Select from '$lib/shared/components/forms/Select.svelte';
  import Card from '$lib/shared/components/layout/Card.svelte';
  import Badge from '$lib/shared/components/display/Badge.svelte';
  import Spinner from '$lib/shared/components/display/Spinner.svelte';
  import { clientsStore } from '../../stores';
  import { canManage, canSeeProjects } from '$lib/plugins/time/display';
  import { getProjects, type Project } from '$lib/shared/api/time';
  import { loadAll } from '$lib/shared/utils/files';
  import type { Client, ClientStatus, UpdateClientRequest } from '$lib/shared/api/clients';

  let client: Client | null = null;
  let projects: Project[] = [];
  let loading = true;
  let editing = false;
  let saving = false;

  let editName = '';
  let editEmail = '';
  let editPhone = '';
  let editCreditLimit = '';
  let editStatus: ClientStatus = 'active';

  const statusOptions = [
    { value: 'active', label: t('Active') },
    { value: 'inactive', label: t('Inactive') },
    { value: 'suspended', label: t('Suspended') }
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

  function formatDate(dateString: string): string {
    return new Date(dateString).toLocaleDateString(locale, {
      year: 'numeric',
      month: 'long',
      day: 'numeric'
    });
  }

  function startEditing() {
    if (client) {
      editName = client.name;
      editEmail = client.email;
      editPhone = client.phone;
      editCreditLimit = String(client.creditLimit);
      editStatus = client.status;
      editing = true;
    }
  }

  function cancelEditing() {
    editing = false;
  }

  async function saveChanges() {
    if (!client) return;

    const data: UpdateClientRequest = {};
    if (editName !== client.name) data.name = editName;
    if (editEmail !== client.email) data.email = editEmail;
    if (editPhone !== client.phone) data.phone = editPhone;
    if ((parseFloat(editCreditLimit) || 0) !== client.creditLimit) {
      data.creditLimit = parseFloat(editCreditLimit) || 0;
    }
    if (editStatus !== client.status) data.status = editStatus;

    saving = true;
    try {
      await clientsStore.updateClient(client.id, data);
      client = await clientsStore.loadClient(client.id);
      editing = false;
    } catch (error) {
      toast.error(errorMessage(error, t('The changes could not be saved')));
    } finally {
      saving = false;
    }
  }

  async function handleDelete() {
    if (!client) return;
    if (confirm(t('Are you sure you want to delete {0}?', client.name))) {
      try {
        await clientsStore.deleteClient(client.id);
        goto('/clients');
      } catch (error) {
        toast.error(errorMessage(error, t('The client could not be deleted')));
      }
    }
  }

  onMount(async () => {
    const clientId = $page.params.id;
    try {
      client = await clientsStore.loadClient(clientId);
    } catch (error) {
      toast.error(errorMessage(error, t('The client could not be loaded')));
    } finally {
      loading = false;
    }
    if (client && $canSeeProjects) {
      projects = await loadAll((page, pageSize) => getProjects({ clientId, page, pageSize, sortBy: 'name', sortOrder: 'asc' })).catch(() => []);
    }
  });
</script>

<svelte:head>
  <title>{client ? client.name : t('Client')} | ERP System</title>
</svelte:head>

<div class="page-container">
  {#if loading}
    <div class="loading-container">
      <Spinner size="lg" />
      <p>{t('Loading client...')}</p>
    </div>
  {:else if !client}
    <div class="error-container">
      <p>{t('Client not found')}</p>
      <Button variant="secondary" on:click={() => goto('/clients')}>
        {t('Back to Clients')}
      </Button>
    </div>
  {:else}
    <div class="page-header">
      <div class="header-content">
        <div class="header-nav">
          <Button variant="ghost" size="sm" on:click={() => goto('/clients')}>
            {t('← Back to Clients')}
          </Button>
        </div>
        <h1 class="page-title">{client.name}</h1>
        <div class="header-meta">
          <Badge variant={getStatusBadgeVariant(client.status)}>
            {value(client.status)}
          </Badge>
          <span class="meta-item">{t('Code: {0}', client.code)}</span>
          <span class="meta-item">{t('Created: {0}', formatDate(client.createdAt))}</span>
        </div>
      </div>
      <div class="header-actions">
        {#if editing}
          <Button variant="secondary" on:click={cancelEditing} disabled={saving}>
            {t('Cancel')}
          </Button>
          <Button variant="primary" on:click={saveChanges} loading={saving}>
            {saving ? t('Saving...') : t('Save Changes')}
          </Button>
        {:else}
          <Button needs="client:write" variant="secondary" on:click={startEditing}>
            {t('Edit')}
          </Button>
          <Button needs="client:delete" variant="danger" on:click={handleDelete}>
            {t('Delete')}
          </Button>
        {/if}
      </div>
    </div>

    <div class="content-grid">
      <Card>
        <h2 class="card-title">{t('Contact Information')}</h2>
        {#if editing}
          <div class="edit-form">
            <Input
              id="name"
              label={t('Name')}
              type="text"
              bind:value={editName}
              required
            />
            <Input
              id="email"
              label={t('Email')}
              type="email"
              bind:value={editEmail}
              required
            />
            <Input
              id="phone"
              label={t('Phone')}
              type="tel"
              bind:value={editPhone}
            />
            <Select
              id="status"
              label={t('Status')}
              options={statusOptions}
              bind:value={editStatus}
            />
          </div>
        {:else}
          <dl class="info-list">
            <div class="info-item">
              <dt>{t('Email')}</dt>
              <dd><a href="mailto:{client.email}">{client.email}</a></dd>
            </div>
            <div class="info-item">
              <dt>{t('Phone')}</dt>
              <dd>{client.phone || '-'}</dd>
            </div>
            <div class="info-item">
              <dt>{t('VAT Number')}</dt>
              <dd>{client.vatNumber || '-'}</dd>
            </div>
            <div class="info-item">
              <dt>{t('Registration Number')}</dt>
              <dd>{client.registrationNumber || '-'}</dd>
            </div>
            <div class="info-item">
              <dt>{t('Status')}</dt>
              <dd>
                <Badge variant={getStatusBadgeVariant(client.status)}>
                  {value(client.status)}
                </Badge>
              </dd>
            </div>
          </dl>
        {/if}
      </Card>

      <Card>
        <h2 class="card-title">{t('Credit Information')}</h2>
        {#if editing}
          <Input
            id="creditLimit"
              disabled={!$can('client:credit')}
            label={t('Credit Limit')}
            type="number"
            bind:value={editCreditLimit}
            min="0"
            step="0.01"
          />
        {:else}
          <dl class="info-list">
            <div class="info-item">
              <dt>{t('Credit Limit')}</dt>
              <dd>{formatCurrency(client.creditLimit)}</dd>
            </div>
            <div class="info-item">
              <dt>{t('Current Balance')}</dt>
              <dd>{formatCurrency(client.currentBalance)}</dd>
            </div>
            <div class="info-item">
              <dt>{t('Available Credit')}</dt>
              <dd class="available-credit">
                {formatCurrency(Math.max(client.creditLimit - client.currentBalance, 0))}
              </dd>
            </div>
          </dl>
        {/if}
      </Card>

      <Card>
        <h2 class="card-title">{t('Billing Address')}</h2>
        {#if client.billingAddress && (client.billingAddress.street || client.billingAddress.city)}
          <address class="address">
            {#if client.billingAddress.street}
              <span>{client.billingAddress.street}</span>
            {/if}
            {#if client.billingAddress.city || client.billingAddress.state || client.billingAddress.postalCode}
              <span>
                {#if client.billingAddress.city}{client.billingAddress.city}{/if}
                {#if client.billingAddress.city && client.billingAddress.state}, {/if}
                {#if client.billingAddress.state}{client.billingAddress.state}{/if}
                {#if client.billingAddress.postalCode} {client.billingAddress.postalCode}{/if}
              </span>
            {/if}
            {#if client.billingAddress.country}
              <span>{client.billingAddress.country}</span>
            {/if}
          </address>
        {:else}
          <p class="no-address">{t('No billing address on file')}</p>
        {/if}
      </Card>

      <Card>
        <h2 class="card-title">{t('Tags')}</h2>
        {#if client.tags && client.tags.length > 0}
          <div class="tags">
            {#each client.tags as tag}
              <Badge variant="gray">{tag}</Badge>
            {/each}
          </div>
        {:else}
          <p class="no-tags">{t('No tags assigned')}</p>
        {/if}
      </Card>

      {#if $canSeeProjects}
        <Card>
          <h2 class="card-title">{t('Projects')}</h2>
          <ul class="space-y-2 text-sm">
            {#each projects as project (project.id)}
              <li><Link class="text-primary-600 hover:underline" href="/time/projects/{project.id}">{project.name}</Link>{#if project.status !== 'active'} <Badge variant="gray">{value(project.status)}</Badge>{/if}</li>
            {:else}
              <li class="no-tags">{t('No projects for this client')}</li>
            {/each}
          </ul>
          {#if $canManage && client.status === 'active'}
            <div class="mt-3"><Button needs={['time:read', 'time:manage']} variant="secondary" size="sm" on:click={() => goto(`/time/projects/new?clientId=${client?.id}`)}>{t('New Project')}</Button></div>
          {/if}
        </Card>
      {/if}
    </div>
  {/if}
</div>

<style>
  .page-container {
    padding: 1.5rem;
    max-width: 1200px;
    margin: 0 auto;
  }

  .loading-container,
  .error-container {
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    padding: 3rem;
    gap: 1rem;
    color: var(--color-gray-500);
  }

  .page-header {
    display: flex;
    justify-content: space-between;
    align-items: flex-start;
    margin-bottom: 1.5rem;
    gap: 1rem;
    flex-wrap: wrap;
  }

  .header-nav {
    margin-bottom: 0.5rem;
  }

  .page-title {
    font-size: 1.875rem;
    font-weight: 700;
    color: var(--color-gray-900);
    margin: 0;
  }

  .header-meta {
    display: flex;
    align-items: center;
    gap: 1rem;
    margin-top: 0.5rem;
    flex-wrap: wrap;
  }

  .meta-item {
    color: var(--color-gray-500);
    font-size: 0.875rem;
  }

  .header-actions {
    display: flex;
    gap: 0.75rem;
  }

  .content-grid {
    display: grid;
    grid-template-columns: repeat(2, 1fr);
    gap: 1.5rem;
  }

  .card-title {
    font-size: 1rem;
    font-weight: 600;
    color: var(--color-gray-900);
    margin: 0 0 1rem 0;
  }

  .edit-form {
    display: flex;
    flex-direction: column;
    gap: 1rem;
  }

  .info-list {
    display: flex;
    flex-direction: column;
    gap: 1rem;
  }

  .info-item {
    display: flex;
    justify-content: space-between;
    align-items: center;
    padding-bottom: 0.75rem;
    border-bottom: 1px solid var(--color-gray-100);
  }

  .info-item:last-child {
    border-bottom: none;
    padding-bottom: 0;
  }

  .info-item dt {
    color: var(--color-gray-500);
    font-size: 0.875rem;
  }

  .info-item dd {
    color: var(--color-gray-900);
    font-weight: 500;
    margin: 0;
  }

  .info-item dd a {
    color: var(--color-primary-600);
    text-decoration: none;
  }

  .info-item dd a:hover {
    text-decoration: underline;
  }

  .available-credit {
    color: var(--color-green-600);
    font-weight: 600;
  }

  .address {
    font-style: normal;
    line-height: 1.6;
    color: var(--color-gray-700);
  }

  .address span {
    display: block;
  }

  .no-address,
  .no-tags {
    color: var(--color-gray-400);
    font-style: italic;
  }

  .tags {
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem;
  }

  @media (max-width: 768px) {
    .content-grid {
      grid-template-columns: 1fr;
    }

    .page-header {
      flex-direction: column;
    }

    .header-actions {
      width: 100%;
      justify-content: flex-end;
    }
  }
</style>
