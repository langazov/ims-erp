<script lang="ts">
  import { locale, t, value } from '$lib/i18n';
  import type { Option } from '$lib/shared/utils/options';
  import { roleOptions as loadRoleOptions } from '$lib/plugins/users/permissions';
  import { goto } from '$lib/router';
  import { onMount } from 'svelte';
  import Button from '$lib/shared/components/forms/Button.svelte';
  import Input from '$lib/shared/components/forms/Input.svelte';
  import Select from '$lib/shared/components/forms/Select.svelte';
  import Card from '$lib/shared/components/layout/Card.svelte';
  import Table from '$lib/shared/components/data/Table.svelte';
  import Badge from '$lib/shared/components/display/Badge.svelte';
  import Spinner from '$lib/shared/components/display/Spinner.svelte';
  import Alert from '$lib/shared/components/display/Alert.svelte';
  import Modal from '$lib/shared/components/layout/Modal.svelte';
  import Pagination from '$lib/shared/components/data/Pagination.svelte';
  import Avatar from '$lib/shared/components/display/Avatar.svelte';
  import { getUsers, deleteUser } from '$lib/shared/api/users';
  import type { User, UserFilter } from '$lib/shared/api/users';
  import { errorMessage } from '$lib/shared/api';
  import { latest } from '$lib/shared/utils/latest';

  const newest = latest();

  let users: User[] = [];
  let loading = true;
  let error: string | null = null;
  let searchQuery = '';
  let statusFilter: string = '';
  let roleFilter: string = '';
  let currentPage = 1;
  let totalPages = 1;
  let totalItems = 0;
  let pageSize = 10;
  let deleteUserId: string | null = null;

  const statusOptions = [
    { value: '', label: t('All Statuses') },
    { value: 'active', label: t('Active') },
    { value: 'inactive', label: t('Inactive') },
    { value: 'locked', label: t('Locked') },
    { value: 'suspended', label: t('Suspended') }
  ];

  let roleOptions: Option[] = [{ value: '', label: t('All Roles') }];

  const columns = [
    { key: 'user', label: t('User'), sortable: true },
    { key: 'email', label: t('Email'), sortable: true },
    { key: 'role', label: t('Role or groups'), sortable: true },
    { key: 'status', label: t('Status'), sortable: true },
    { key: 'lastLogin', label: t('Last Login'), sortable: true },
    { key: 'actions', label: t('Actions'), sortable: false }
  ];

  function getStatusVariant(status: string): 'green' | 'gray' | 'yellow' | 'red' {
    switch (status) {
      case 'active': return 'green';
      case 'pending': return 'yellow';
      case 'locked': return 'red';
      case 'inactive': return 'gray';
      default: return 'gray';
    }
  }

  function getRoleVariant(role: string): 'purple' | 'blue' | 'gray' | 'orange' {
    switch (role) {
      case 'admin': return 'purple';
      case 'manager': return 'blue';
      case 'user': return 'gray';
      case 'viewer': return 'orange';
      default: return 'gray';
    }
  }

  function formatDate(date: string | null): string {
    if (!date) return t('Never');
    return new Date(date).toLocaleDateString(locale, {
      month: 'short',
      day: 'numeric',
      year: 'numeric',
      hour: '2-digit',
      minute: '2-digit'
    });
  }

  async function loadUsers() {
    loading = true;
    error = null;
    try {
      const filter: UserFilter = { page: currentPage, pageSize };
      if (searchQuery) filter.search = searchQuery;
      if (roleFilter) filter.role = roleFilter as UserFilter['role'];
      if (statusFilter) filter.status = statusFilter as UserFilter['status'];
      const response = await newest(getUsers(filter));
      users = response.data;
      totalItems = response.total;
      totalPages = response.totalPages;
    } catch (err) {
      error = err instanceof Error ? err.message : t('Failed to load users');
    } finally {
      loading = false;
    }
  }

  function handleSearch() {
    currentPage = 1;
    loadUsers();
  }

  function handleRowClick(user: User) {
    goto(`/users/${user.id}`);
  }

  function handleEdit(user: User, event: Event) {
    event.stopPropagation();
    goto(`/users/${user.id}/edit`);
  }

  async function handleDelete(user: User, event: Event) {
    event.stopPropagation();
    deleteUserId = user.id;
  }

  async function confirmDelete() {
    if (!deleteUserId) return;
    try {
      await deleteUser(deleteUserId);
      deleteUserId = null;
      await loadUsers();
    } catch (err) {
      deleteUserId = null; // the message is behind the dialog
      error = errorMessage(err, t('Failed to delete user'));
    }
  }

  function handlePageChange(newPage: number) {
    currentPage = newPage;
    loadUsers();
  }

  onMount(() => {
    loadRoleOptions(t('All Roles')).then((options) => (roleOptions = options)).catch(() => {}); // the list works without the filter
    loadUsers();
  });
</script>

<svelte:head>
  <title>{t('Users')} | ERP System</title>
</svelte:head>

<div class="page-container">
  <div class="page-header">
    <div class="header-content">
      <h1 class="page-title">{t('Users')}</h1>
      <p class="page-description">{t('Manage system users and permissions')}</p>
    </div>
    <div class="header-actions">
      <Button variant="secondary" on:click={() => goto('/users/authy')}>{t('Move to IMS Authy')}</Button>
      <Button needs="user:write" variant="primary" on:click={() => goto('/users/new')}>
        {t('Add User')}
      </Button>
    </div>
  </div>

  {#if error}
    <Alert variant="error" dismissible on:dismiss={() => error = null}>
      {error}
    </Alert>
  {/if}

  <Card>
    <div class="filters">
      <div class="filter-row">
        <div class="filter-item search-filter">
          <Input
            id="search"
            label={t('Search')}
            type="search"
            placeholder={t('Search users...')}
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
          <Select
            id="role"
            label={t('Role')}
            options={roleOptions}
            bind:value={roleFilter}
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

    {#if loading}
      <div class="loading-container">
        <Spinner size="lg" />
        <p>{t('Loading users...')}</p>
      </div>
    {:else if users.length === 0}
      <div class="empty-container">
        <svg class="w-16 h-16 text-gray-300 mb-4" fill="none" stroke="currentColor" viewBox="0 0 24 24">
          <path stroke-linecap="round" stroke-linejoin="round" stroke-width="1.5" d="M12 4.354a4 4 0 110 5.292M15 21H3v-1a6 6 0 0112 0v1zm0 0h6v-1a6 6 0 00-9-5.197M13 7a4 4 0 11-8 0 4 4 0 018 0z" />
        </svg>
        <p class="text-gray-500 mb-4">{t('No users found')}</p>
        <Button needs="user:write" variant="primary" on:click={() => goto('/users/new')}>
          {t('Add Your First User')}
        </Button>
      </div>
    {:else}
      <Table {columns}>
        <tbody>
          {#each users as user}
            <tr on:click={() => handleRowClick(user)} class="clickable-row">
              <td>
                <div class="flex items-center gap-3">
                  <Avatar fallback={user.name} size="sm" />
                  <div>
                    <div class="font-medium">{user.name}</div>
                    {#if (user as any).mfaEnabled}
                      <span class="text-xs text-green-600">{t('MFA Enabled')}</span>
                    {/if}
                  </div>
                </div>
              </td>
              <td>{user.email}</td>
              <td>
                {#if user.authy?.linked}
                  {#each user.authy.groups as group}<Badge variant="blue">{group}</Badge> {:else}-{/each}
                {:else}
                  <Badge variant={getRoleVariant(user.role)}>
                    {value(user.role)}
                  </Badge>
                {/if}
                {#if user.authy?.request}<Badge variant="yellow">{t('Wants to be linked')}</Badge>{/if}
              </td>
              <td>
                <Badge variant={getStatusVariant(user.status)}>
                  {value(user.status)}
                </Badge>
              </td>
              <td class="text-sm text-gray-500">{formatDate(user.lastLogin)}</td>
              <td>
                <div class="actions-cell">
                  <Button needs="user:write" variant="ghost" size="sm" on:click={(e) => handleEdit(user, e)}>
                    {t('Edit')}
                  </Button>
                  <Button needs="user:delete" variant="ghost" size="sm" on:click={(e) => handleDelete(user, e)}>
                    {t('Delete')}
                  </Button>
                </div>
              </td>
            </tr>
          {/each}
        </tbody>
      </Table>

      <Pagination
        {currentPage}
        {totalPages}
        {totalItems}
        bind:pageSize
        on:pageChange={(e) => handlePageChange(e.detail)}
      />
    {/if}
  </Card>
</div>

{#if deleteUserId}
  <Modal
    open={true}
    title={t('Delete User')}
    size="sm"
    on:close={() => (deleteUserId = null)}
  >
    <p>{t('Are you sure you want to delete this user? This action cannot be undone.')}</p>
    
    <svelte:fragment slot="footer" let:close>
      <Button variant="secondary" on:click={close}>{t('Cancel')}</Button>
      <Button variant="danger" on:click={confirmDelete}>{t('Delete')}</Button>
    </svelte:fragment>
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
  .empty-container {
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    padding: 3rem;
    gap: 1rem;
    color: var(--color-gray-500);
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
</style>
