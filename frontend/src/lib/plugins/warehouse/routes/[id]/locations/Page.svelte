<script lang="ts">
  import { locale, t, value } from '$lib/i18n';
  import { createLocation, deleteLocation, getLocations, updateLocation, type LocationType, type WarehouseLocation } from '$lib/shared/api/warehouse';
  import Checkbox from '$lib/shared/components/forms/Checkbox.svelte';
  import { errorMessage } from '$lib/shared/api';
  import { onMount } from 'svelte';
  import { page } from '$lib/router';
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

  const warehouseId = $page.params.id;

  let locations: WarehouseLocation[] = [];
  let loading = true;
  let error: string | null = null;
  let showAddModal = false;
  let editingLocation: WarehouseLocation | null = null;
  let deleteLocationId: string | null = null;
  let typeFilter = '';
  let currentPage = 1;
  let pageSize = 10;

  $: found = locations.filter((l) => !typeFilter || l.type === typeFilter);
  $: totalPages = Math.max(1, Math.ceil(found.length / pageSize));
  $: if (currentPage > totalPages) currentPage = totalPages;
  $: shown = found.slice((currentPage - 1) * pageSize, currentPage * pageSize);

  // Form fields
  let locationCode = '';
  let locationName = '';
  let locationType: LocationType = 'bin';
  let place = { zone: '', aisle: '', rack: '', bin: '' };
  let isActive = true;
  let saving = false;
  let locationCapacity = '';
  let formErrors: Record<string, string> = {};

  const typeOptions = [
    { value: '', label: t('All Types') },
    { value: 'zone', label: t('Zone') },
    { value: 'aisle', label: t('Aisle') },
    { value: 'rack', label: t('Rack') },
    { value: 'shelf', label: t('Shelf') },
    { value: 'bin', label: t('Bin') }
  ];

  const locationTypeOptions = [
    { value: 'zone', label: t('Zone') },
    { value: 'aisle', label: t('Aisle') },
    { value: 'rack', label: t('Rack') },
    { value: 'shelf', label: t('Shelf') },
    { value: 'bin', label: t('Bin') }
  ];

  const columns = [
    { key: 'code', label: t('Code'), sortable: true },
    { key: 'name', label: t('Name'), sortable: true },
    { key: 'type', label: t('Type'), sortable: true },
    { key: 'capacity', label: t('Capacity'), sortable: true },
    { key: 'utilization', label: t('Utilization'), sortable: false },
    { key: 'status', label: t('Status'), sortable: true },
    { key: 'actions', label: t('Actions'), sortable: false }
  ];

  async function loadLocations() {
    loading = true;
    error = null;
    try {
      locations = (await getLocations(warehouseId)).sort((a, b) => a.code.localeCompare(b.code, undefined, { numeric: true }));
    } catch (err) {
      error = errorMessage(err, t('Failed to load locations'));
    } finally {
      loading = false;
    }
  }

  function getTypeVariant(type: string): 'blue' | 'purple' | 'green' | 'yellow' | 'gray' {
    switch (type) {
      case 'zone': return 'blue';
      case 'aisle': return 'purple';
      case 'rack': return 'green';
      case 'shelf': return 'yellow';
      case 'bin': return 'gray';
      default: return 'gray';
    }
  }


  function getCapacityPercentage(location: WarehouseLocation): number {
    if (location.capacity === 0) return 0;
    return Math.min(100, Math.round((location.occupancy / location.capacity) * 100));
  }

  function resetForm() {
    locationCode = '';
    locationName = '';
    locationType = 'bin';
    place = { zone: '', aisle: '', rack: '', bin: '' };
    isActive = true;
    locationCapacity = '';
    formErrors = {};
    editingLocation = null;
  }

  function validateForm(): boolean {
    formErrors = {};
    if (!locationCode.trim()) formErrors.code = t('Code is required');
    const capacity = Number(locationCapacity || 0);
    if (!Number.isInteger(capacity) || capacity < 0) formErrors.capacity = t('Capacity must be a whole number');
    return Object.keys(formErrors).length === 0;
  }

  function openAddModal() {
    resetForm();
    showAddModal = true;
  }

  function openEditModal(location: WarehouseLocation) {
    editingLocation = location;
    locationCode = location.code;
    locationName = location.name;
    locationType = location.type;
    place = { zone: location.zone, aisle: location.aisle, rack: location.rack, bin: location.bin };
    isActive = location.isActive;
    locationCapacity = location.capacity.toString();
    formErrors = {};
    showAddModal = true;
  }

  async function handleSave() {
    if (!validateForm()) return;
    saving = true;
    try {
      const data = {
        code: locationCode.trim(),
        name: locationName.trim(),
        type: locationType,
        ...place,
        isActive,
        capacity: Number(locationCapacity || 0)
      };
      if (editingLocation) await updateLocation(warehouseId, editingLocation.id, data);
      else await createLocation(warehouseId, data);
      showAddModal = false;
      await loadLocations();
    } catch (err) {
      formErrors = { form: errorMessage(err, t('Failed to save location')) };
    } finally {
      saving = false;
    }
  }

  async function confirmDelete() {
    if (!deleteLocationId) return;
    try {
      await deleteLocation(warehouseId, deleteLocationId);
      await loadLocations();
    } catch (err) {
      error = errorMessage(err, t('Failed to delete location'));
    } finally {
      deleteLocationId = null;
    }
  }


  onMount(() => {
    loadLocations();
  });
</script>

<svelte:head>
  <title>{t('Warehouse Locations')} | ERP System</title>
</svelte:head>

<div class="page-container">
  <div class="page-header">
    <div class="header-content">
      <h1 class="page-title">{t('Warehouse Locations')}</h1>
      <p class="page-description">{t('Manage storage locations within the warehouse')}</p>
    </div>
    <div class="header-actions">
      <Button needs="warehouse:write" variant="primary" on:click={openAddModal}>
        {t('Add Location')}
      </Button>
    </div>
  </div>

  {#if error}
    <Alert variant="error" dismissible on:dismiss={() => error = null} class="mb-4">
      {error}
    </Alert>
  {/if}

  <Card>
    <div class="filters">
      <div class="filter-row">
        <div class="filter-item">
          <Select
            id="typeFilter"
            label={t('Filter by Type')}
            options={typeOptions}
            bind:value={typeFilter}
            on:change={() => (currentPage = 1)}
          />
        </div>
      </div>
    </div>

    {#if loading}
      <div class="loading-container">
        <Spinner size="lg" />
        <p>{t('Loading locations...')}</p>
      </div>
    {:else if found.length === 0}
      <div class="empty-container">
        <svg class="w-16 h-16 text-gray-300 mb-4" fill="none" stroke="currentColor" viewBox="0 0 24 24">
          <path stroke-linecap="round" stroke-linejoin="round" stroke-width="1.5" d="M19 21V5a2 2 0 00-2-2H7a2 2 0 00-2 2v16m14 0h2m-2 0h-5m-9 0H3m2 0h5M9 7h1m-1 4h1m4-4h1m-1 4h1m-5 10v-5a1 1 0 011-1h2a1 1 0 011 1v5m-4 0h4" />
        </svg>
        <p class="text-gray-500 mb-4">{t('No locations found')}</p>
        <Button needs="warehouse:write" variant="primary" on:click={openAddModal}>
          {t('Add First Location')}
        </Button>
      </div>
    {:else}
      <Table columns={columns} data={shown}>
        <tbody>
          {#each shown as location (location.id)}
            <tr>
              <td class="font-medium">{location.code}</td>
              <td>{location.name}</td>
              <td>
                <Badge variant={getTypeVariant(location.type)}>
                  {value(location.type, 'n')}
                </Badge>
              </td>
              <td>{location.capacity ? location.capacity.toLocaleString(locale) : t('No limit')}</td>
              <td>
                <div class="utilization-cell">
                  <div class="w-20 bg-gray-200 rounded-full h-2">
                    <div 
                      class="h-2 rounded-full"
                      class:bg-green-500={getCapacityPercentage(location) < 50}
                      class:bg-yellow-500={getCapacityPercentage(location) >= 50 && getCapacityPercentage(location) < 80}
                      class:bg-red-500={getCapacityPercentage(location) >= 80}
                      style="width: {getCapacityPercentage(location)}%"
                    />
                  </div>
                  <span class="text-xs text-gray-500">{location.capacity ? `${getCapacityPercentage(location)}%` : t('{0} units', location.occupancy)}</span>
                </div>
              </td>
              <td>
                <Badge variant={location.isActive ? 'green' : 'gray'}>
                  {location.isActive ? 'active' : 'inactive'}
                </Badge>
              </td>
              <td>
                <div class="actions-cell">
                  <Button needs="warehouse:write" variant="ghost" size="sm" on:click={() => openEditModal(location)}>
                    {t('Edit')}
                  </Button>
                  <Button needs="warehouse:write" variant="ghost" size="sm" on:click={() => deleteLocationId = location.id}>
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
        totalItems={found.length}
        bind:pageSize
        on:pageChange={(e) => (currentPage = e.detail)}
      />
    {/if}
  </Card>
</div>

<Modal
  bind:open={showAddModal}
  title={editingLocation ? t('Edit Location') : t('Add Location')}
  size="lg"
>
  <div class="modal-form">
    {#if formErrors.form}
      <Alert variant="error">{formErrors.form}</Alert>
    {/if}
    <div class="form-row">
      <Input
        id="locationCode"
        label={t('Code')}
        type="text"
        placeholder="e.g., A-01"
        bind:value={locationCode}
        required
        error={formErrors.code}
      />
    </div>
    <div class="form-row">
      <Input
        id="locationName"
        label={t('Name')}
        type="text"
        placeholder={t('Same as the code if empty')}
        bind:value={locationName}
      />
    </div>
    <div class="form-row">
      <Select
        id="locationType"
        label={t('Type')}
        options={locationTypeOptions}
        bind:value={locationType}
        required
      />
    </div>
    <div class="form-row">
      <div class="grid grid-cols-2 md:grid-cols-4 gap-4">
        <Input id="zone" label={t('Zone')} bind:value={place.zone} />
        <Input id="aisle" label={t('Aisle')} bind:value={place.aisle} />
        <Input id="rack" label={t('Rack')} bind:value={place.rack} />
        <Input id="bin" label={t('Bin')} bind:value={place.bin} />
      </div>
    </div>
    <div class="form-row">
      <Input
        id="locationCapacity"
        label={t('Capacity')}
        type="number"
        placeholder={t('Enter capacity')}
        bind:value={locationCapacity}
        min="0"
        step="1"
        helpText={t('Units that fit here. Empty means no limit.')}
        error={formErrors.capacity}
      />
    </div>
    {#if editingLocation}
      <div class="form-row">
        <Checkbox id="isActive" label={t('Active')} bind:checked={isActive} />
      </div>
    {/if}
  </div>
  
  <svelte:fragment slot="footer" let:close>
    <Button variant="secondary" on:click={close}>{t('Cancel')}</Button>
    <Button variant="primary" on:click={handleSave} loading={saving}>
      {editingLocation ? t('Save Changes') : t('Add Location')}
    </Button>
  </svelte:fragment>
</Modal>

{#if deleteLocationId}
  <Modal
    open={true}
    title={t('Delete Location')}
    size="sm"
  >
    <p>{t('Are you sure you want to delete this location? This action cannot be undone.')}</p>
    
    <svelte:fragment slot="footer" let:close>
      <Button variant="secondary" on:click={() => { close(); deleteLocationId = null; }}>{t('Cancel')}</Button>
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
    max-width: 300px;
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

  .utilization-cell {
    display: flex;
    align-items: center;
    gap: 0.5rem;
  }

  .actions-cell {
    display: flex;
    gap: 0.5rem;
  }

  .modal-form {
    display: grid;
    grid-template-columns: repeat(2, 1fr);
    gap: 1rem;
  }

  .form-row {
    min-width: 0;
  }

  @media (max-width: 640px) {
    .modal-form {
      grid-template-columns: 1fr;
    }

    .filter-item {
      min-width: 100%;
    }
  }
</style>
