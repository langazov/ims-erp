<script lang="ts">
  import { fitTable } from '$lib/shared/actions/fitTable';
  import { can } from '$lib/shared/stores/permissions';
  import { t, value } from '$lib/i18n';
  import { formatCurrency } from '$lib/shared/utils/helpers';
  import { goto } from '$lib/router';
  import { onMount } from 'svelte';
  import Button from '$lib/shared/components/forms/Button.svelte';
  import Input from '$lib/shared/components/forms/Input.svelte';
  import Select from '$lib/shared/components/forms/Select.svelte';
  import Card from '$lib/shared/components/layout/Card.svelte';
  import Badge from '$lib/shared/components/display/Badge.svelte';
  import Spinner from '$lib/shared/components/display/Spinner.svelte';
  import { getProducts, deleteProduct, getProductStats } from '$lib/shared/api/products';
  import type { Product, ProductStatus } from '$lib/shared/api/products';
  import { latest } from '$lib/shared/utils/latest';

  const newest = latest();

  let products: Product[] = [];
  let total = 0;
  let totalPages = 1;
  let currentPage = 1;
  let loading = true;
  let error = '';
  let searchQuery = '';
  let categoryFilter = '';
  let statusFilter: ProductStatus | '' = '';
  let stats: { total: number; active: number; lowStock: number; outOfStock: number } | null = null;
  let deleteConfirmId = '';
  let deleteConfirmName = '';
  let deleting = false;

  const statusOptions = [
    { value: '', label: t('All Statuses') },
    { value: 'active', label: t('Active') },
    { value: 'inactive', label: t('Inactive') },
    { value: 'discontinued', label: t('Discontinued') }
  ];

  function statusVariant(status: ProductStatus): 'green' | 'gray' | 'red' {
    if (status === 'active') return 'green';
    if (status === 'discontinued') return 'red';
    return 'gray';
  }

  async function load() {
    loading = true;
    error = '';
    try {
      const res = await newest(getProducts({
        search: searchQuery || undefined,
        category: categoryFilter || undefined,
        status: statusFilter || undefined,
        page: currentPage,
        pageSize: 20
      }));
      products = res.data;
      total = res.total;
      totalPages = res.totalPages;
    } catch (e: any) {
      error = e.message || t('Failed to load products');
    } finally {
      loading = false;
    }
  }

  async function loadStats() {
    try { stats = await getProductStats(); } catch {}
  }

  async function confirmDelete(id: string, name: string) {
    deleteConfirmId = id;
    deleteConfirmName = name;
  }

  async function doDelete() {
    deleting = true;
    try {
      await deleteProduct(deleteConfirmId);
      deleteConfirmId = '';
      await load();
      await loadStats();
    } catch (e: any) {
      error = e.message || t('Delete failed');
    } finally {
      deleting = false;
    }
  }

  onMount(() => { load(); loadStats(); });
</script>

<div class="page-container">
  <div class="page-header">
    <div>
      <h1 class="page-title">{t('Products')}</h1>
      <p class="page-description">{t('Manage your product catalog')}</p>
    </div>
    <Button needs="product:write" variant="primary" on:click={() => goto('/products/new')}>{t('+ Add Product')}</Button>
  </div>

  {#if stats}
    <div class="stats-grid">
      <Card><div class="stat"><span class="stat-label">{t('Total')}</span><span class="stat-value">{stats.total}</span></div></Card>
      <Card><div class="stat"><span class="stat-label">{t('Active')}</span><span class="stat-value text-green">{stats.active}</span></div></Card>
      <Card><div class="stat"><span class="stat-label">{t('Low Stock')}</span><span class="stat-value text-yellow">{stats.lowStock}</span></div></Card>
      <Card><div class="stat"><span class="stat-label">{t('Out of Stock')}</span><span class="stat-value text-red">{stats.outOfStock}</span></div></Card>
    </div>
  {/if}

  <Card>
    <div class="filters">
      <div class="filter-row">
        <div class="filter-item search-filter">
          <Input placeholder={t('Search by name or SKU...')} bind:value={searchQuery} on:input={load} />
        </div>
        <div class="filter-item">
          <Input placeholder={t('Filter by category...')} bind:value={categoryFilter} on:input={load} />
        </div>
        <div class="filter-item">
          <Select options={statusOptions} bind:value={statusFilter} on:change={load} />
        </div>
      </div>
    </div>

    {#if loading}
      <div class="loading-container"><Spinner size="lg" /><span>{t('Loading products...')}</span></div>
    {:else if error}
      <div class="error-container"><p class="error-message">{error}</p><Button variant="secondary" on:click={load}>{t('Retry')}</Button></div>
    {:else if products.length === 0}
      <div class="empty-container">
        <p>{t('No products found.')}</p>
        <Button needs="product:write" variant="primary" on:click={() => goto('/products/new')}>{t('Add First Product')}</Button>
      </div>
    {:else}
      <table use:fitTable class="data-table">
        <thead>
          <tr>
            <th>{t('SKU')}</th><th>{t('Name')}</th><th>{t('Category')}</th><th>{t('Price')}</th>{#if $can('product:cost')}<th>{t('Cost')}</th>{/if}<th>{t('Stock')}</th><th>{t('Status')}</th><th>{t('Actions')}</th>
          </tr>
        </thead>
        <tbody>
          {#each products as p}
            <tr class="clickable-row" on:click={() => goto(`/products/${p.id}`)}>
              <td class="mono">{p.sku}</td>
              <td class="font-medium">{p.name}</td>
              <td>{p.category || '—'}</td>
              <td>{formatCurrency(p.price)}</td>
              {#if $can('product:cost')}<td>{formatCurrency(p.cost ?? 0)}</td>{/if}
              <td>
                {#if p.stockQuantity <= p.lowStockThreshold && p.stockQuantity > 0}
                  <Badge variant="yellow">{p.stockQuantity} {value(p.unit || 'units')}</Badge>
                {:else if p.stockQuantity === 0}
                  <Badge variant="red">{t('Out of stock')}</Badge>
                {:else}
                  {p.stockQuantity} {value(p.unit || 'units')}
                {/if}
              </td>
              <td><Badge variant={statusVariant(p.status)}>{value(p.status)}</Badge></td>
              <td>
                <div class="actions-cell" on:click|stopPropagation>
                  <Button needs="product:write" size="sm" variant="secondary" on:click={() => goto(`/products/${p.id}/edit`)}>{t('Edit')}</Button>
                  <Button needs="product:delete" size="sm" variant="danger" on:click={() => confirmDelete(p.id, p.name)}>{t('Delete')}</Button>
                </div>
              </td>
            </tr>
          {/each}
        </tbody>
      </table>

      {#if totalPages > 1}
        <div class="pagination">
          <Button variant="secondary" disabled={currentPage === 1} on:click={() => { currentPage--; load(); }}>{t('Previous')}</Button>
          <span class="pagination-info">{t('Page {0} of {1} ({2} total)', currentPage, totalPages, total)}</span>
          <Button variant="secondary" disabled={currentPage === totalPages} on:click={() => { currentPage++; load(); }}>{t('Next')}</Button>
        </div>
      {/if}
    {/if}
  </Card>
</div>

{#if deleteConfirmId}
  <div class="modal-overlay">
    <div class="modal">
      <h3>{t('Delete Product')}</h3>
      <p>{t('Are you sure you want to delete')} <strong>{deleteConfirmName}</strong>?</p>
      <div class="modal-actions">
        <Button variant="secondary" on:click={() => deleteConfirmId = ''}>{t('Cancel')}</Button>
        <Button variant="danger" disabled={deleting} on:click={doDelete}>{deleting ? t('Deleting...') : t('Delete')}</Button>
      </div>
    </div>
  </div>
{/if}

<style>
  .stats-grid {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 9.5rem), 1fr));
    gap: 1rem;
    margin-bottom: 1.5rem;
  }

  .stat {
    display: flex;
    flex-direction: column;
    gap: 0.25rem;
    padding: 0.5rem;
  }

  .stat-label {
    font-size: 0.8125rem;
    color: var(--muted);
  }

  .stat-value {
    font-size: 1.5rem;
    font-weight: 700;
  }

  .text-green {
    color: var(--color-green-600);
  }

  .text-yellow {
    color: var(--color-yellow-600);
  }

  .text-red {
    color: var(--color-red-600);
  }

  .data-table {
    width: 100%;
    border-collapse: collapse;
  }

  .data-table th {
    text-align: left;
    padding: 0.75rem 1rem;
    font-size: 0.8125rem;
    font-weight: 600;
    color: var(--muted);
    border-bottom: 1px solid var(--line);
  }

  .data-table td {
    padding: 0.75rem 1rem;
    border-bottom: 1px solid var(--line);
    font-size: 0.9375rem;
  }

  .mono {
    font-size: 0.8rem;
  }

  .font-medium {
    font-weight: 500;
  }

  .error-message {
    color: var(--color-red-600);
  }

  .pagination {
    display: flex;
    align-items: center;
    justify-content: center;
    gap: 1rem;
    margin-top: 1rem;
    padding-top: 1rem;
    border-top: 1px solid var(--line);
  }

  .pagination-info {
    color: var(--ink-soft);
    font-size: 0.9375rem;
  }

  .modal-overlay {
    position: fixed;
    inset: 0;
    background: rgba(0,0,0,0.5);
    display: flex;
    align-items: center;
    justify-content: center;
    z-index: 50;
  }

  .modal {
    background: var(--surface);
    border-radius: 0.5rem;
    padding: 1.5rem;
    max-width: 400px;
    width: 90%;
  }

  .modal h3 {
    margin: 0 0 0.75rem;
    font-size: 1.125rem;
    font-weight: 600;
  }
</style>
