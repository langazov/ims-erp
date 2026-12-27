<script lang="ts">
  import { t, value } from '$lib/i18n';
  import { createCategory, deleteCategory, getCategories, updateCategory, type Category } from '$lib/shared/api/products';
  import { toast } from '$lib/shared/stores/toast';
  import { errorMessage } from '$lib/shared/api';
  import { onMount } from 'svelte';
  import { goto } from '$lib/router';
  import Button from '$lib/shared/components/forms/Button.svelte';
  import Input from '$lib/shared/components/forms/Input.svelte';
  import Textarea from '$lib/shared/components/forms/Textarea.svelte';
  import Card from '$lib/shared/components/layout/Card.svelte';
  import Table from '$lib/shared/components/data/Table.svelte';
  import Badge from '$lib/shared/components/display/Badge.svelte';
  import Spinner from '$lib/shared/components/display/Spinner.svelte';
  import Alert from '$lib/shared/components/display/Alert.svelte';
  import Modal from '$lib/shared/components/layout/Modal.svelte';

  let categories: Category[] = [];
  let loading = true;
  let error: string | null = null;
  let saving = false;
  let searchQuery = '';

  // Modals
  let showCreateModal = false;
  let showEditModal = false;
  let showDeleteModal = false;
  let selectedCategory: Category | null = null;

  // Form fields
  let categoryName = '';
  let categorySlug = '';
  let categoryDescription = '';
  let categoryParent = '';
  let categoryStatus: string = 'active';
  let categorySortOrder = '0';

  const columns = [
    { key: 'name', label: t('Name'), sortable: true },
    { key: 'slug', label: t('Slug'), sortable: true },
    { key: 'productCount', label: t('Products'), sortable: true },
    { key: 'status', label: t('Status'), sortable: true },
    { key: 'sortOrder', label: t('Order'), sortable: true },
    { key: 'actions', label: t('Actions'), sortable: false }
  ];

  async function loadCategories() {
    error = null;
    try {
      categories = await getCategories();
    } catch (err) {
      error = errorMessage(err, t('Failed to load categories'));
    } finally {
      loading = false;
    }
  }

  /** Runs a change and loads the list again. Returns false if it failed. */
  async function change(action: () => Promise<unknown>, done: string, failed: string): Promise<boolean> {
    saving = true;
    try {
      await action();
      toast.success(done);
      await loadCategories();
      return true;
    } catch (err) {
      toast.error(errorMessage(err, failed));
      return false;
    } finally {
      saving = false;
    }
  }

  const formValues = () => ({
    name: categoryName.trim(),
    slug: categorySlug.trim(),
    description: categoryDescription,
    parentId: categoryParent || '',
    status: categoryStatus,
    sortOrder: parseInt(categorySortOrder, 10) || 0
  });

  function getStatusVariant(status: string): 'green' | 'gray' {
    return status === 'active' ? 'green' : 'gray';
  }


  function generateSlug(name: string): string {
    return name
      .toLowerCase()
      .replace(/[^a-z0-9]+/g, '-')
      .replace(/^-+|-+$/g, '');
  }

  function handleNameChange() {
    if (!categorySlug || categorySlug === generateSlug(categoryName.slice(0, -1))) {
      categorySlug = generateSlug(categoryName);
    }
  }

  function openCreateModal() {
    categoryName = '';
    categorySlug = '';
    categoryDescription = '';
    categoryParent = '';
    categoryStatus = 'active';
    categorySortOrder = '0';
    showCreateModal = true;
  }

  function openEditModal(category: Category) {
    selectedCategory = category;
    categoryName = category.name;
    categorySlug = category.slug;
    categoryDescription = category.description;
    categoryParent = category.parentId || '';
    categoryStatus = category.status;
    categorySortOrder = category.sortOrder.toString();
    showEditModal = true;
  }

  function openDeleteModal(category: Category) {
    selectedCategory = category;
    showDeleteModal = true;
  }

  async function handleCreateCategory() {
    if (await change(() => createCategory(formValues()), t('Category created'), t('Failed to create category'))) showCreateModal = false;
  }

  async function handleUpdateCategory() {
    if (await change(() => updateCategory(selectedCategory!.id, formValues()), t('Category saved'), t('Failed to update category'))) showEditModal = false;
  }

  async function handleDeleteCategory() {
    if (await change(() => deleteCategory(selectedCategory!.id), t('Category deleted'), t('Failed to delete category'))) showDeleteModal = false;
  }


  /** Every category with its depth, children right below their parent. A search shows a flat list. */
  function flatten(all: Category[], query: string): { category: Category; depth: number }[] {
    if (query) {
      return all.filter((c) => `${c.name} ${c.slug} ${c.description}`.toLowerCase().includes(query)).map((category) => ({ category, depth: 0 }));
    }
    const below = (parentId: string | null, depth: number): { category: Category; depth: number }[] =>
      all.filter((c) => (c.parentId ?? null) === parentId).flatMap((category) => [{ category, depth }, ...below(category.id, depth + 1)]);
    return below(null, 0);
  }

  $: rows = flatten(categories, searchQuery.trim().toLowerCase());

  onMount(() => {
    loadCategories();
  });
</script>

<svelte:head>
  <title>{t('Product Categories')} | ERP System</title>
</svelte:head>

<div class="page-container">
  <div class="page-header">
    <div class="header-content">
      <h1 class="page-title">{t('Product Categories')}</h1>
      <p class="page-description">{t('Manage your product catalog categories')}</p>
    </div>
    <div class="header-actions">
      <Button needs="product:write" variant="primary" on:click={openCreateModal}>
        {t('Add Category')}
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
        <div class="filter-item search-filter">
          <Input
            id="search"
            label={t('Search')}
            type="search"
            placeholder={t('Search categories...')}
            bind:value={searchQuery}
          />
        </div>
      </div>
    </div>

    {#if loading}
      <div class="loading-container">
        <Spinner size="lg" />
        <p>{t('Loading categories...')}</p>
      </div>
    {:else if rows.length === 0}
      <div class="empty-container">
        <svg class="w-16 h-16 text-gray-300 mb-4" fill="none" stroke="currentColor" viewBox="0 0 24 24">
          <path stroke-linecap="round" stroke-linejoin="round" stroke-width="1.5" d="M19 11H5m14 0a2 2 0 012 2v6a2 2 0 01-2 2H5a2 2 0 01-2-2v-6a2 2 0 012-2m14 0V9a2 2 0 00-2-2M5 11V9a2 2 0 012-2m0 0V5a2 2 0 012-2h6a2 2 0 012 2v2M7 7h10" />
        </svg>
        <p class="text-gray-500 mb-4">{t('No categories found')}</p>
        <Button needs="product:write" variant="primary" on:click={openCreateModal}>
          {t('Create First Category')}
        </Button>
      </div>
    {:else}
      <div class="categories-tree">
        {#each rows as { category, depth } (category.id)}
          <div class="category-group">
            <div class="category-item" class:main={depth === 0} class:child={depth > 0} style:margin-left="{depth * 1.5}rem">
              <div class="category-info">
                <span class="category-name">{category.name}</span>
                <span class="category-meta">
                  {t('{0} • {1} products', category.slug, category.productCount)}
                </span>
              </div>
              <div class="category-actions">
                <Badge variant={getStatusVariant(category.status)}>
                  {value(category.status, 'f')}
                </Badge>
                <Button needs="product:write" variant="ghost" size="sm" on:click={() => openEditModal(category)}>
                  {t('Edit')}
                </Button>
                <Button needs="product:write" variant="ghost" size="sm" on:click={() => openDeleteModal(category)}>
                  {t('Delete')}
                </Button>
              </div>
            </div>
          </div>
        {/each}
      </div>
    {/if}
  </Card>
</div>

<!-- Create Category Modal -->
<Modal
  bind:open={showCreateModal}
  title={t('Create Category')}
  size="md"
>
  <div class="modal-form">
    <div class="form-row">
      <Input
        id="categoryName"
        label={t('Category Name')}
        type="text"
        placeholder={t('Enter category name')}
        bind:value={categoryName}
        on:input={handleNameChange}
        required
      />
    </div>
    <div class="form-row">
      <Input
        id="categorySlug"
        label={t('Slug')}
        type="text"
        placeholder={t('category-slug')}
        bind:value={categorySlug}
        helper={t('Used in URLs')}
      />
    </div>
    <div class="form-row">
      <Textarea
        id="categoryDescription"
        label={t('Description')}
        placeholder={t('Enter category description')}
        bind:value={categoryDescription}
        rows={3}
        maxLength={500}
      />
    </div>
    <div class="form-row two-col">
      <div class="form-item">
        <label class="form-label">{t('Parent Category')}</label>
        <select
          id="categoryParent"
          bind:value={categoryParent}
          class="form-select"
        >
          <option value="">{t('None (Root Category)')}</option>
          {#each categories.filter(c => !c.parentId) as cat}
            <option value={cat.id}>{cat.name}</option>
          {/each}
        </select>
      </div>
      <Input
        id="categorySortOrder"
        label={t('Sort Order')}
        type="number"
        placeholder="0"
        bind:value={categorySortOrder}
        min="0"
        step="1"
      />
    </div>
    <div class="form-row">
      <div class="form-item">
        <label class="form-label">{t('Status')}</label>
        <select
          id="categoryStatus"
          bind:value={categoryStatus}
          class="form-select"
        >
          <option value="active">{t('Active')}</option>
          <option value="inactive">{t('Inactive')}</option>
        </select>
      </div>
    </div>
  </div>
  
  <svelte:fragment slot="footer" let:close>
    <Button variant="secondary" on:click={close} disabled={saving}>
      {t('Cancel')}
    </Button>
    <Button variant="primary" on:click={handleCreateCategory} loading={saving}>
      {saving ? t('Creating...') : t('Create Category')}
    </Button>
  </svelte:fragment>
</Modal>

<!-- Edit Category Modal -->
<Modal
  bind:open={showEditModal}
  title={t('Edit Category')}
  size="md"
>
  <div class="modal-form">
    <div class="form-row">
      <Input
        id="editCategoryName"
        label={t('Category Name')}
        type="text"
        bind:value={categoryName}
        required
      />
    </div>
    <div class="form-row">
      <Input
        id="editCategorySlug"
        label={t('Slug')}
        type="text"
        bind:value={categorySlug}
        helper={t('Used in URLs')}
      />
    </div>
    <div class="form-row">
      <Textarea
        id="editCategoryDescription"
        label={t('Description')}
        bind:value={categoryDescription}
        rows={3}
        maxLength={500}
      />
    </div>
    <div class="form-row two-col">
      <div class="form-item">
        <label class="form-label">{t('Parent Category')}</label>
        <select
          id="editCategoryParent"
          bind:value={categoryParent}
          class="form-select"
          disabled={!!selectedCategory?.id && categories.some(c => c.parentId === selectedCategory?.id)}
        >
          <option value="">{t('None (Root Category)')}</option>
          {#each categories.filter(c => !c.parentId && c.id !== selectedCategory?.id) as cat}
            <option value={cat.id}>{cat.name}</option>
          {/each}
        </select>
        {#if selectedCategory?.id && categories.some(c => c.parentId === selectedCategory?.id)}
          <span class="helper-text">{t('Cannot change parent: has subcategories')}</span>
        {/if}
      </div>
      <Input
        id="editCategorySortOrder"
        label={t('Sort Order')}
        type="number"
        bind:value={categorySortOrder}
        min="0"
        step="1"
      />
    </div>
    <div class="form-row">
      <div class="form-item">
        <label class="form-label">{t('Status')}</label>
        <select
          id="editCategoryStatus"
          bind:value={categoryStatus}
          class="form-select"
        >
          <option value="active">{t('Active')}</option>
          <option value="inactive">{t('Inactive')}</option>
        </select>
      </div>
    </div>
  </div>
  
  <svelte:fragment slot="footer" let:close>
    <Button variant="secondary" on:click={close} disabled={saving}>
      {t('Cancel')}
    </Button>
    <Button variant="primary" on:click={handleUpdateCategory} loading={saving}>
      {saving ? t('Saving...') : t('Save Changes')}
    </Button>
  </svelte:fragment>
</Modal>

<!-- Delete Category Modal -->
<Modal
  bind:open={showDeleteModal}
  title={t('Delete Category')}
  size="sm"
>
  <p>{t('Are you sure you want to delete the category')} <strong>{selectedCategory?.name}</strong>?</p>
  {#if selectedCategory?.productCount && selectedCategory.productCount > 0}
    <p class="warning-text">
      {t('This category contains {0} products. Move them to another category first.', selectedCategory.productCount)}
    </p>
  {/if}
  
  <svelte:fragment slot="footer" let:close>
    <Button variant="secondary" on:click={() => { close(); showDeleteModal = false; }} disabled={saving}>
      {t('Cancel')}
    </Button>
    <Button variant="danger" on:click={handleDeleteCategory} loading={saving}>
      {saving ? t('Deleting...') : t('Delete')}
    </Button>
  </svelte:fragment>
</Modal>

<style>
  .page-container {
    padding: 1.5rem;
    max-width: 1200px;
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

  .categories-tree {
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
  }

  .category-group {
    border: 1px solid var(--color-gray-200);
    border-radius: 0.5rem;
    overflow: hidden;
  }

  .category-item {
    display: flex;
    justify-content: space-between;
    align-items: center;
    padding: 1rem;
    border-bottom: 1px solid var(--color-gray-100);
  }

  .category-item:last-child {
    border-bottom: none;
  }

  .category-item.main {
    background-color: var(--color-gray-50);
    font-weight: 500;
  }

  .category-item.child {
    padding-left: 2rem;
  }

  .category-info {
    display: flex;
    flex-direction: column;
    gap: 0.25rem;
  }

  .category-name {
    font-weight: 600;
    color: var(--color-gray-900);
  }

  .category-meta {
    font-size: 0.875rem;
    color: var(--color-gray-500);
  }

  .category-actions {
    display: flex;
    align-items: center;
    gap: 0.5rem;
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

  .form-row.two-col {
    display: grid;
    grid-template-columns: repeat(2, 1fr);
    gap: 1rem;
  }

  .form-item {
    display: flex;
    flex-direction: column;
    gap: 0.25rem;
  }

  .form-label {
    font-size: 0.875rem;
    font-weight: 500;
    color: var(--color-gray-700);
  }

  .form-select {
    padding: 0.5rem 0.75rem;
    border: 1px solid var(--color-gray-300);
    border-radius: 0.375rem;
    background-color: white;
    font-size: 0.875rem;
    color: var(--color-gray-900);
  }

  .form-select:focus {
    outline: none;
    border-color: var(--color-primary-500);
    ring: 2px solid var(--color-primary-200);
  }

  .form-select:disabled {
    background-color: var(--color-gray-100);
    cursor: not-allowed;
  }

  .helper-text {
    font-size: 0.75rem;
    color: var(--color-gray-500);
  }

  .warning-text {
    color: var(--color-yellow-600);
    font-size: 0.875rem;
    margin-top: 0.5rem;
  }

  @media (max-width: 640px) {
    .page-header {
      flex-direction: column;
      gap: 1rem;
    }

    .form-row.two-col {
      grid-template-columns: 1fr;
    }

    .category-item {
      flex-direction: column;
      align-items: flex-start;
      gap: 0.5rem;
    }

    .category-actions {
      width: 100%;
      justify-content: flex-end;
    }
  }
</style>
