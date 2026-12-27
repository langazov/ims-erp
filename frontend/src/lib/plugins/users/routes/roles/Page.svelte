<script lang="ts">
  import { server, t, value } from '$lib/i18n';
  import { permissionModules, type PermissionModule } from '$lib/plugins/users/permissions';
  import { can, grants } from '$lib/shared/stores/permissions';
  import { toast } from '$lib/shared/stores/toast';
  import { createRole, deleteRole, getPermissionList, getRoles, updateRole, type Role } from '$lib/shared/api/users';
  import { errorMessage } from '$lib/shared/api';
  import { onMount } from 'svelte';
  import Button from '$lib/shared/components/forms/Button.svelte';
  import Input from '$lib/shared/components/forms/Input.svelte';
  import Card from '$lib/shared/components/layout/Card.svelte';
  import Badge from '$lib/shared/components/display/Badge.svelte';
  import Spinner from '$lib/shared/components/display/Spinner.svelte';
  import Alert from '$lib/shared/components/display/Alert.svelte';
  import Modal from '$lib/shared/components/layout/Modal.svelte';

  let roles: Role[] = [];
  let modules: PermissionModule[] = [];
  let loading = true;
  let error: string | null = null;
  let saving = false;
  let formError = '';

  // Modals
  let showCreateModal = false;
  let showEditModal = false;
  let showDeleteModal = false;
  let selectedRole: Role | null = null;

  // Form fields
  let roleName = '';
  let roleDescription = '';
  let selectedPermissions: string[] = [];

  $: availablePermissions = modules.flatMap((module) => module.permissions.map((permission) => ({ ...permission, name: `${module.name}: ${permission.name}` })));
  $: readOnly = (selectedRole?.isSystem ?? false) || !$can('user:write');

  async function loadRoles() {
    loading = true;
    error = null;
    try {
      const [list, all] = await Promise.all([getPermissionList(), getRoles()]);
      modules = permissionModules(list);
      roles = all;
    } catch (err) {
      error = errorMessage(err, t('Failed to load roles'));
    } finally {
      loading = false;
    }
  }

  function getRoleBadgeVariant(roleId: string): 'purple' | 'blue' | 'gray' | 'orange' {
    switch (roleId) {
      case 'admin': return 'purple';
      case 'manager': return 'blue';
      case 'user': return 'gray';
      case 'viewer': return 'orange';
      default: return 'gray';
    }
  }

  function openCreateModal() {
    selectedRole = null;
    formError = '';
    roleName = '';
    roleDescription = '';
    selectedPermissions = [];
    showCreateModal = true;
  }

  function openEditModal(role: Role) {
    selectedRole = role;
    formError = '';
    roleName = role.name;
    roleDescription = role.description;
    selectedPermissions = availablePermissions.filter((p) => grants(role.permissions, p.id)).map((p) => p.id);
    showEditModal = true;
  }

  function openDeleteModal(role: Role) {
    selectedRole = role;
    showDeleteModal = true;
  }

  function togglePermission(permissionId: string) {
    if (selectedPermissions.includes(permissionId)) {
      selectedPermissions = selectedPermissions.filter(p => p !== permissionId);
    } else {
      selectedPermissions = [...selectedPermissions, permissionId];
    }
  }

  function selectAllPermissions() {
    selectedPermissions = availablePermissions.map(p => p.id);
  }

  function deselectAllPermissions() {
    selectedPermissions = [];
  }

  async function save(done: string) {
    if (!roleName.trim()) {
      formError = t('Enter a role name');
      return;
    }
    saving = true;
    formError = '';
    try {
      const data = { name: roleName.trim(), description: roleDescription.trim(), permissions: selectedPermissions };
      if (selectedRole) await updateRole(selectedRole.id, data);
      else await createRole(data);
      showCreateModal = false;
      showEditModal = false;
      toast.success(done);
      await loadRoles();
    } catch (err) {
      formError = errorMessage(err, t('Failed to save the role'));
    } finally {
      saving = false;
    }
  }


  async function handleDeleteRole() {
    if (!selectedRole) return;
    saving = true;
    try {
      await deleteRole(selectedRole.id);
      toast.success(t('Role deleted'));
      await loadRoles();
    } catch (err) {
      error = errorMessage(err, t('Failed to delete role'));
    } finally {
      showDeleteModal = false;
      saving = false;
    }
  }


  onMount(() => {
    loadRoles();
  });
</script>

<svelte:head>
  <title>{t('Role Management')} | ERP System</title>
</svelte:head>

<div class="page-container">
  <div class="page-header">
    <div class="header-content">
      <h1 class="page-title">{t('Role Management')}</h1>
      <p class="page-description">{t('Manage user roles and their permissions')}</p>
    </div>
    <div class="header-actions">
      <Button needs="user:write" variant="primary" on:click={openCreateModal}>
        {t('Create Role')}
      </Button>
    </div>
  </div>

  {#if error}
    <Alert variant="error" dismissible on:dismiss={() => error = null} class="mb-4">
      {error}
    </Alert>
  {/if}

  <Card>
    {#if loading}
      <div class="loading-container">
        <Spinner size="lg" />
        <p>{t('Loading roles...')}</p>
      </div>
    {:else if roles.length === 0}
      <div class="empty-container">
        <svg class="w-16 h-16 text-gray-300 mb-4" fill="none" stroke="currentColor" viewBox="0 0 24 24">
          <path stroke-linecap="round" stroke-linejoin="round" stroke-width="1.5" d="M17 20h5v-2a3 3 0 00-5.356-1.857M17 20H7m10 0v-2c0-.656-.126-1.283-.356-1.857M7 20H2v-2a3 3 0 015.356-1.857M7 20v-2c0-.656.126-1.283.356-1.857m0 0a5.002 5.002 0 019.288 0M15 7a3 3 0 11-6 0 3 3 0 016 0zm6 3a2 2 0 11-4 0 2 2 0 014 0zM7 10a2 2 0 11-4 0 2 2 0 014 0z" />
        </svg>
        <p class="text-gray-500 mb-4">{t('No roles found')}</p>
        <Button needs="user:write" variant="primary" on:click={openCreateModal}>
          {t('Create First Role')}
        </Button>
      </div>
    {:else}
      <div class="roles-grid">
        {#each roles as role}
          <div class="role-card">
            <div class="role-header">
              <div class="role-title">
                <h3>{role.isSystem ? value(role.name) : role.name}</h3>
                {#if role.isSystem}
                  <Badge variant="blue" size="sm">{t('System')}</Badge>
                {/if}
              </div>
              <Badge variant={getRoleBadgeVariant(role.id)}>
                {t('{0}/{1} permissions', availablePermissions.filter((p) => grants(role.permissions, p.id)).length, availablePermissions.length)}
              </Badge>
            </div>
            <p class="role-description">{role.isSystem ? server(role.description) : role.description}</p>
            <div class="role-stats">
              <div class="stat">
                <span class="stat-value">{role.userCount}</span>
                <span class="stat-label">{t('users')}</span>
              </div>
            </div>
            <div class="role-actions">
              <Button variant="secondary" size="sm" on:click={() => openEditModal(role)}>
                {role.isSystem || !$can('user:write') ? t('View Permissions') : t('Edit Role')}
              </Button>
              {#if !role.isSystem}
                <Button needs="user:write" variant="ghost" size="sm" on:click={() => openDeleteModal(role)}>
                  {t('Delete')}
                </Button>
              {/if}
            </div>
          </div>
        {/each}
      </div>
    {/if}
  </Card>
</div>

<!-- Create Role Modal -->
<Modal
  bind:open={showCreateModal}
  title={t('Create Role')}
  size="lg"
>
  <div class="modal-form">
    {#if formError}
      <Alert variant="error">{formError}</Alert>
    {/if}
    <div class="form-row">
      <Input
        id="roleName"
        label={t('Role Name')}
        type="text"
        placeholder={t('Enter role name')}
        bind:value={roleName}
        required
      />
    </div>
    <div class="form-row">
      <Input
        id="roleDescription"
        label={t('Description')}
        type="text"
        placeholder={t('Enter role description')}
        bind:value={roleDescription}
      />
    </div>
    <div class="form-row">
      <div class="permissions-header">
        <label class="form-label">{t('Permissions')}</label>
        <div class="permission-actions">
          <Button variant="ghost" size="sm" on:click={selectAllPermissions}>
            {t('Select All')}
          </Button>
          <Button variant="ghost" size="sm" on:click={deselectAllPermissions}>
            {t('Deselect All')}
          </Button>
        </div>
      </div>
      <div class="permissions-grid">
        {#each availablePermissions as permission}
          <label class="permission-item">
            <input
              type="checkbox"
              checked={selectedPermissions.includes(permission.id)}
              on:change={() => togglePermission(permission.id)}
            />
            <div class="permission-info">
              <span class="permission-name">{permission.name}</span>
              <span class="permission-desc">{permission.description}</span>
            </div>
          </label>
        {/each}
      </div>
    </div>
  </div>
  
  <svelte:fragment slot="footer" let:close>
    <Button variant="secondary" on:click={close} disabled={saving}>
      {t('Cancel')}
    </Button>
    <Button variant="primary" on:click={() => save('Role created')} loading={saving}>
      {saving ? t('Creating...') : t('Create Role')}
    </Button>
  </svelte:fragment>
</Modal>

<!-- Edit Role Modal -->
<Modal
  bind:open={showEditModal}
  title="{readOnly ? t('Built-in role') : t('Edit Role')}: {selectedRole?.name ?? ''}"
  size="lg"
>
  <div class="modal-form">
    {#if formError}
      <Alert variant="error">{formError}</Alert>
    {/if}
    <div class="form-row">
      <Input
        id="editRoleName"
        label={t('Role Name')}
        type="text"
        bind:value={roleName}
        required
        disabled={readOnly}
      />
    </div>
    <div class="form-row">
      <Input
        id="editRoleDescription"
        label={t('Description')}
        type="text"
        bind:value={roleDescription}
        disabled={readOnly}
      />
    </div>
    <div class="form-row">
      <div class="permissions-header">
        <label class="form-label">{t('Permissions')}</label>
        <div class="permission-actions">
          <Button variant="ghost" size="sm" on:click={selectAllPermissions} disabled={readOnly}>
            {t('Select All')}
          </Button>
          <Button variant="ghost" size="sm" on:click={deselectAllPermissions} disabled={readOnly}>
            {t('Deselect All')}
          </Button>
        </div>
      </div>
      <div class="permissions-grid">
        {#each availablePermissions as permission}
          <label class="permission-item">
            <input
              type="checkbox"
              checked={selectedPermissions.includes(permission.id)}
              on:change={() => togglePermission(permission.id)}
              disabled={readOnly}
            />
            <div class="permission-info">
              <span class="permission-name">{permission.name}</span>
              <span class="permission-desc">{permission.description}</span>
            </div>
          </label>
        {/each}
      </div>
    </div>
  </div>
  
  <svelte:fragment slot="footer" let:close>
    <Button variant="secondary" on:click={close} disabled={saving}>
      {t('Cancel')}
    </Button>
    <Button variant="primary" on:click={() => save('Role saved')} loading={saving} disabled={readOnly}>
      {saving ? t('Saving...') : t('Save Changes')}
    </Button>
  </svelte:fragment>
</Modal>

<!-- Delete Role Modal -->
<Modal
  bind:open={showDeleteModal}
  title={t('Delete Role')}
  size="sm"
>
  <p>{t('Are you sure you want to delete the role')} <strong>{selectedRole?.name}</strong>?</p>
  {#if selectedRole?.userCount && selectedRole.userCount > 0}
    <p class="warning-text">
      {t('This role is assigned to {0} users. Please reassign them before deleting.', selectedRole.userCount)}
    </p>
  {/if}
  
  <svelte:fragment slot="footer" let:close>
    <Button variant="secondary" on:click={() => { close(); showDeleteModal = false; }} disabled={saving}>
      {t('Cancel')}
    </Button>
    <Button variant="danger" on:click={handleDeleteRole} loading={saving}>
      {saving ? t('Deleting...') : t('Delete')}
    </Button>
  </svelte:fragment>
</Modal>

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
    gap: 0.5rem;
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

  .roles-grid {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(350px, 1fr));
    gap: 1rem;
  }

  .role-card {
    border: 1px solid var(--color-gray-200);
    border-radius: 0.75rem;
    padding: 1.5rem;
    background-color: white;
    display: flex;
    flex-direction: column;
    gap: 1rem;
  }

  .role-header {
    display: flex;
    justify-content: space-between;
    align-items: flex-start;
    gap: 0.5rem;
  }

  .role-title {
    display: flex;
    align-items: center;
    gap: 0.5rem;
  }

  .role-title h3 {
    font-size: 1.125rem;
    font-weight: 600;
    color: var(--color-gray-900);
    margin: 0;
  }

  .role-description {
    color: var(--color-gray-600);
    font-size: 0.875rem;
    margin: 0;
    flex: 1;
  }

  .role-stats {
    display: flex;
    gap: 1rem;
  }

  .stat {
    display: flex;
    align-items: baseline;
    gap: 0.25rem;
  }

  .stat-value {
    font-size: 1.25rem;
    font-weight: 600;
    color: var(--color-gray-900);
  }

  .stat-label {
    font-size: 0.875rem;
    color: var(--color-gray-500);
  }

  .role-actions {
    display: flex;
    gap: 0.5rem;
    padding-top: 1rem;
    border-top: 1px solid var(--color-gray-100);
  }

  .modal-form {
    display: flex;
    flex-direction: column;
    gap: 1rem;
  }

  .form-row {
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
  }

  .form-label {
    font-size: 0.875rem;
    font-weight: 500;
    color: var(--color-gray-700);
  }

  .permissions-header {
    display: flex;
    justify-content: space-between;
    align-items: center;
  }

  .permission-actions {
    display: flex;
    gap: 0.5rem;
  }

  .permissions-grid {
    display: grid;
    grid-template-columns: repeat(2, 1fr);
    gap: 0.75rem;
    max-height: 400px;
    overflow-y: auto;
    padding: 0.75rem;
    border: 1px solid var(--color-gray-200);
    border-radius: 0.5rem;
    background-color: var(--color-gray-50);
  }

  .permission-item {
    display: flex;
    align-items: flex-start;
    gap: 0.75rem;
    padding: 0.5rem;
    border-radius: 0.375rem;
    cursor: pointer;
    transition: background-color 0.15s;
  }

  .permission-item:hover {
    background-color: white;
  }

  .permission-item input[type="checkbox"] {
    margin-top: 0.125rem;
    width: 1rem;
    height: 1rem;
    accent-color: var(--color-primary-600);
  }

  .permission-info {
    display: flex;
    flex-direction: column;
    gap: 0.125rem;
  }

  .permission-name {
    font-size: 0.875rem;
    font-weight: 500;
    color: var(--color-gray-900);
  }

  .permission-desc {
    font-size: 0.75rem;
    color: var(--color-gray-500);
  }

  .warning-text {
    color: var(--color-yellow-600);
    font-size: 0.875rem;
    margin-top: 0.5rem;
  }

  @media (max-width: 768px) {
    .page-header {
      flex-direction: column;
      gap: 1rem;
    }

    .roles-grid {
      grid-template-columns: 1fr;
    }

    .permissions-grid {
      grid-template-columns: 1fr;
    }
  }
</style>
