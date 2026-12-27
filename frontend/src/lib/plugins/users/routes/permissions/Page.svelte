<script lang="ts">
  import { t, value } from '$lib/i18n';
  import { permissionModules, type PermissionModule } from '$lib/plugins/users/permissions';
  import { can, grants } from '$lib/shared/stores/permissions';
  import { toast } from '$lib/shared/stores/toast';
  import { getPermissionList, getRoles, updateRole, type Role } from '$lib/shared/api/users';
  import { errorMessage } from '$lib/shared/api';
  import { onMount } from 'svelte';
  import Button from '$lib/shared/components/forms/Button.svelte';
  import Card from '$lib/shared/components/layout/Card.svelte';
  import Badge from '$lib/shared/components/display/Badge.svelte';
  import Spinner from '$lib/shared/components/display/Spinner.svelte';
  import Alert from '$lib/shared/components/display/Alert.svelte';
  import Modal from '$lib/shared/components/layout/Modal.svelte';

  interface RolePermissions {
    [roleId: string]: string[];
  }

  const icons: Record<string, string> = {
    client: 'M12 4.354a4 4 0 110 5.292M15 21H3v-1a6 6 0 0112 0v1zm0 0h6v-1a6 6 0 00-9-5.197M13 7a4 4 0 11-8 0 4 4 0 018 0z',
    product: 'M20 7l-8-4-8 4m16 0l-8 4m8-4v10l-8 4m0-10L4 7m8 4v10M4 7v10l8 4',
    inventory: 'M9 5H7a2 2 0 00-2 2v12a2 2 0 002 2h10a2 2 0 002-2V7a2 2 0 00-2-2h-2M9 5a2 2 0 002 2h2a2 2 0 002-2M9 5a2 2 0 012-2h2a2 2 0 012 2',
    warehouse: 'M19 21V5a2 2 0 00-2-2H7a2 2 0 00-2 2v16m14 0h2m-2 0h-5m-9 0H3m2 0h5M9 7h1m-1 4h1m4-4h1m-1 4h1m-5 10v-5a1 1 0 011-1h2a1 1 0 011 1v5m-4 0h4',
    invoice: 'M9 12h6m-6 4h6m2 5H7a2 2 0 01-2-2V5a2 2 0 012-2h5.586a1 1 0 01.707.293l5.414 5.414a1 1 0 01.293.707V19a2 2 0 01-2 2z',
    order: 'M16 11V7a4 4 0 00-8 0v4M5 9h14l1 12H4L5 9z',
    payment: 'M3 10h18M7 15h1m4 0h1m-7 4h12a3 3 0 003-3V8a3 3 0 00-3-3H6a3 3 0 00-3 3v8a3 3 0 003 3z',
    document: 'M9 12h6m-6 4h6m2 5H7a2 2 0 01-2-2V5a2 2 0 012-2h5.586a1 1 0 01.707.293l5.414 5.414a1 1 0 01.293.707V19a2 2 0 01-2 2z',
    user: 'M12 4.354a4 4 0 110 5.292M15 21H3v-1a6 6 0 0112 0v1zm0 0h6v-1a6 6 0 00-9-5.197M13 7a4 4 0 11-8 0 4 4 0 018 0z'
  };
  const defaultIcon = 'M9 12l2 2 4-4m6 2a9 9 0 11-18 0 9 9 0 0118 0z';

  let modules: PermissionModule[] = [];
  let roles: Role[] = [];
  let rolePermissions: RolePermissions = {};
  let loading = true;
  let error: string | null = null;
  let saving = false;
  /** Roles with changes that are not saved yet */
  let changed = new Set<string>();
  $: hasChanges = changed.size > 0;
  let showSaveModal = false;

  async function loadPermissions() {
    loading = true;
    error = null;
    try {
      const [list, all] = await Promise.all([getPermissionList(), getRoles()]);
      modules = permissionModules(list);
      roles = all;
      const ids = modules.flatMap((module) => module.permissions.map((permission) => permission.id));
      rolePermissions = Object.fromEntries(all.map((role) => [role.id, ids.filter((id) => grants(role.permissions, id))]));
      changed = new Set();
    } catch (err) {
      error = errorMessage(err, t('Failed to load permissions'));
    } finally {
      loading = false;
    }
  }


  function togglePermission(roleId: string, permissionId: string) {
    const currentPermissions = rolePermissions[roleId] || [];
    if (currentPermissions.includes(permissionId)) {
      rolePermissions = {
        ...rolePermissions,
        [roleId]: currentPermissions.filter(p => p !== permissionId)
      };
    } else {
      rolePermissions = {
        ...rolePermissions,
        [roleId]: [...currentPermissions, permissionId]
      };
    }
    changed = new Set(changed).add(roleId);
  }

  function toggleAllForRole(roleId: string, module: PermissionModule, checked: boolean) {
    const modulePermissions = module.permissions.map(p => p.id);
    const currentPermissions = rolePermissions[roleId] || [];
    
    if (checked) {
      // Add all module permissions
      const newPermissions = [...new Set([...currentPermissions, ...modulePermissions])];
      rolePermissions = { ...rolePermissions, [roleId]: newPermissions };
    } else {
      // Remove all module permissions
      rolePermissions = {
        ...rolePermissions,
        [roleId]: currentPermissions.filter(p => !modulePermissions.includes(p))
      };
    }
    changed = new Set(changed).add(roleId);
  }

  function isAllModulePermissions(permissions: string[], module: PermissionModule): boolean {
    return module.permissions.every((p) => permissions.includes(p.id));
  }

  function isSomeModulePermissions(permissions: string[], module: PermissionModule): boolean {
    return module.permissions.some((p) => permissions.includes(p.id)) && !isAllModulePermissions(permissions, module);
  }

  async function handleSave() {
    saving = true;
    error = null;
    try {
      for (const id of [...changed]) {
        await updateRole(id, { permissions: rolePermissions[id] });
        changed.delete(id);
        changed = changed;
      }
      toast.success(t('Permissions saved'));
    } catch (err) {
      const name = roles.find((role) => changed.has(role.id))?.name;
      error = `${name ? `${name}: ` : ''}${errorMessage(err, t('Failed to save permissions'))}`;
    } finally {
      saving = false;
    }
  }

  function handleCancel() {
    if (hasChanges) {
      showSaveModal = true;
    }
  }

  function confirmCancel() {
    showSaveModal = false;
    loadPermissions();
  }

  onMount(() => {
    loadPermissions();
  });
</script>

<svelte:head>
  <title>{t('Permission Management')} | ERP System</title>
</svelte:head>

<div class="page-container">
  <div class="page-header">
    <div class="header-content">
      <h1 class="page-title">{t('Permission Management')}</h1>
      <p class="page-description">{t('Built-in roles cannot be changed. Create a role under Roles to choose its permissions here.')}</p>
    </div>
    <div class="header-actions">
      {#if hasChanges}
        <Button variant="secondary" on:click={handleCancel}>
          {t('Cancel')}
        </Button>
      {/if}
      <Button needs="user:write" variant="primary" on:click={handleSave} loading={saving} disabled={!hasChanges}>
        {saving ? t('Saving...') : t('Save Changes')}
      </Button>
    </div>
  </div>

  {#if error}
    <Alert variant="error" dismissible on:dismiss={() => error = null} class="mb-4">
      {error}
    </Alert>
  {/if}

  {#if hasChanges}
    <Alert variant="warning" class="mb-4">
      {t('You have unsaved changes. Don\'t forget to save your modifications.')}
    </Alert>
  {/if}

  <Card>
    {#if loading}
      <div class="loading-container">
        <Spinner size="lg" />
        <p>{t('Loading permissions...')}</p>
      </div>
    {:else}
      <div class="permissions-matrix" style="--roles: {roles.length}">
        <div class="matrix-header">
          <div class="module-header">{t('Module / Permission')}</div>
          {#each roles as role}
            <div class="role-header">
              <Badge variant={role.isSystem ? 'gray' : 'blue'} size="md">
                {role.isSystem ? value(role.name) : role.name}
              </Badge>
            </div>
          {/each}
        </div>

        {#each modules as module}
          <div class="module-section">
            <div class="module-title-row">
              <div class="module-title">
                <svg class="module-icon" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                  <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d={icons[module.id] ?? defaultIcon} />
                </svg>
                <span>{module.name}</span>
              </div>
              {#each roles as role}
                <div class="role-checkbox">
                  <input
                    type="checkbox"
                    checked={isAllModulePermissions(rolePermissions[role.id], module)}
                    indeterminate={isSomeModulePermissions(rolePermissions[role.id], module)}
                    disabled={role.isSystem || saving || !$can('user:write')}
                    on:change={(e) => toggleAllForRole(role.id, module, e.currentTarget.checked)}
                    title={t('Toggle all {0} permissions for {1}', module.name, role.name)}
                  />
                </div>
              {/each}
            </div>
            {#each module.permissions as permission}
              <div class="permission-row">
                <div class="permission-info">
                  <span class="permission-name">{permission.name}</span>
                  <span class="permission-desc">{permission.description}</span>
                </div>
                {#each roles as role}
                  <div class="role-checkbox">
                    <input
                      type="checkbox"
                      checked={rolePermissions[role.id].includes(permission.id)}
                      disabled={role.isSystem || saving || !$can('user:write')}
                      on:change={() => togglePermission(role.id, permission.id)}
                      title="{role.name}: {permission.name}"
                    />
                  </div>
                {/each}
              </div>
            {/each}
          </div>
        {/each}
      </div>
    {/if}
  </Card>
</div>

<Modal
  bind:open={showSaveModal}
  title={t('Unsaved Changes')}
  size="sm"
>
  <p>{t('You have unsaved changes. Are you sure you want to discard them?')}</p>
  
  <svelte:fragment slot="footer" let:close>
    <Button variant="secondary" on:click={() => { close(); showSaveModal = false; }}>
      {t('Keep Editing')}
    </Button>
    <Button variant="danger" on:click={confirmCancel}>
      {t('Discard Changes')}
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

  .loading-container {
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    padding: 3rem;
    gap: 1rem;
    color: var(--color-gray-500);
  }

  .permissions-matrix {
    display: flex;
    flex-direction: column;
    border: 1px solid var(--color-gray-200);
    border-radius: 0.5rem;
    overflow: hidden;
  }

  .matrix-header {
    display: grid;
    grid-template-columns: 1fr repeat(var(--roles), 136px);
    background-color: var(--color-gray-50);
    border-bottom: 2px solid var(--color-gray-200);
    font-weight: 600;
  }

  .module-header {
    padding: 1rem;
    color: var(--color-gray-700);
  }

  .role-header {
    padding: 1rem;
    text-align: center;
    display: flex;
    align-items: center;
    justify-content: center;
    border-left: 1px solid var(--color-gray-200);
  }

  .module-section {
    border-bottom: 1px solid var(--color-gray-200);
  }

  .module-section:last-child {
    border-bottom: none;
  }

  .module-title-row {
    display: grid;
    grid-template-columns: 1fr repeat(var(--roles), 136px);
    background-color: var(--color-gray-100);
    font-weight: 600;
    border-bottom: 1px solid var(--color-gray-200);
  }

  .module-title {
    display: flex;
    align-items: center;
    gap: 0.75rem;
    padding: 0.75rem 1rem;
    color: var(--color-gray-900);
  }

  .module-icon {
    width: 1.25rem;
    height: 1.25rem;
    color: var(--color-gray-500);
  }

  .permission-row {
    display: grid;
    grid-template-columns: 1fr repeat(var(--roles), 136px);
    border-bottom: 1px solid var(--color-gray-100);
  }

  .permission-row:last-child {
    border-bottom: none;
  }

  .permission-info {
    display: flex;
    flex-direction: column;
    padding: 0.75rem 1rem;
    padding-left: 2.5rem;
  }

  .permission-name {
    font-size: 0.875rem;
    color: var(--color-gray-700);
  }

  .permission-desc {
    font-size: 0.75rem;
    color: var(--color-gray-500);
  }

  .role-checkbox {
    display: flex;
    align-items: center;
    justify-content: center;
    padding: 0.75rem;
    border-left: 1px solid var(--color-gray-100);
  }

  .role-checkbox input[type="checkbox"] {
    width: 1.25rem;
    height: 1.25rem;
    accent-color: var(--color-primary-600);
    cursor: pointer;
  }

  @media (max-width: 1024px) {
    .matrix-header,
    .module-title-row,
    .permission-row {
      grid-template-columns: 1fr repeat(var(--roles), 80px);
    }

    .role-header,
    .role-checkbox {
      font-size: 0.75rem;
    }
  }

  @media (max-width: 768px) {
    .page-header {
      flex-direction: column;
      gap: 1rem;
    }

    .permissions-matrix {
      overflow-x: auto;
    }

    .matrix-header,
    .module-title-row,
    .permission-row {
      min-width: 600px;
    }
  }
</style>
