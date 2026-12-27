<script lang="ts">
  import { t, value } from '$lib/i18n';
  import { getContext, onMount } from 'svelte';
  import { goto } from '$lib/router';
  import type { Core } from '$lib/core';
  import Button from '$lib/shared/components/forms/Button.svelte';
  import Card from '$lib/shared/components/layout/Card.svelte';
  import Badge from '$lib/shared/components/display/Badge.svelte';
  import { categoryNames, categoryOrder, menuStore } from '../stores';
  import { statusVariant } from '../status';

  const core = getContext<Core>('core');
  let searchQuery = '';

  onMount(() => core.registry.getStore().subscribe(() => menuStore.loadModules(core.registry.getAll())));

  $: query = searchQuery.trim().toLowerCase();
  $: found = $menuStore.modules.filter((m) => `${m.name} ${m.description}`.toLowerCase().includes(query));
  $: categories = Object.fromEntries(categoryOrder.map((name) => [name, found.filter((m) => m.category === name)]));
  $: installed = $menuStore.modules;
  $: enabled = installed.filter((m) => m.status === 'enabled' || m.status === 'loaded').length;
</script>

<svelte:head>
  <title>{t('Modules')} | ERP System</title>
</svelte:head>

<div class="page-container">
  <div class="page-header">
    <div class="header-content">
      <h1 class="page-title">{t('Modules')}</h1>
      <p class="page-description">{t('Access and manage installed modules')}</p>
    </div>
    <div class="header-actions">
      <Button variant="secondary" on:click={() => menuStore.expandAll()}>
        {t('Expand All')}
      </Button>
      <Button variant="secondary" on:click={() => menuStore.collapseAll()}>
        {t('Collapse All')}
      </Button>
    </div>
  </div>

  <Card>
    <div class="search-section">
      <div class="form-group">
        <label for="search" class="form-label">{t('Search Modules')}</label>
        <input
          id="search"
          type="search"
          class="form-input"
          placeholder={t('Search by name or description...')}
          bind:value={searchQuery}
        />
      </div>
    </div>

    <div class="modules-list">
      {#each categoryOrder as category}
        {#if categories[category] && categories[category].length > 0}
          <div class="category-section">
            <button 
              class="category-header"
              on:click={() => menuStore.toggleCategory(category)}
            >
              <div class="category-title">
                <span class="category-icon">
                  {#if query || $menuStore.expandedCategories.includes(category)}
                    ▼
                  {:else}
                    ▶
                  {/if}
                </span>
                <span class="category-name">{categoryNames[category] ?? category}</span>
                <Badge variant="gray">{categories[category].length}</Badge>
              </div>
            </button>

            {#if query || $menuStore.expandedCategories.includes(category)}
              <div class="category-modules">
                {#each categories[category] as module}
                  <div 
                    class="module-card"
                    on:click={() => goto(`/modules/${module.id}`)}
                    on:keypress={(e) => e.key === 'Enter' && goto(`/modules/${module.id}`)}
                    role="button"
                    tabindex="0"
                  >
                    <div class="module-header">
                      <div class="module-info">
                        <h3 class="module-name">{module.name}</h3>
                        <span class="module-version">v{module.version}</span>
                      </div>
                      <Badge variant={statusVariant(module.status)}>
                        {value(module.status)}
                      </Badge>
                    </div>
                    <p class="module-description">{module.description}</p>
                    {#if module.author}
                      <span class="module-author">{t('by {0}', module.author)}</span>
                    {/if}
                  </div>
                {/each}
              </div>
            {/if}
          </div>
        {/if}
      {/each}

      {#if found.length === 0}
        <div class="empty-state">
          <p>{t('No modules found')}</p>
        </div>
      {/if}
    </div>
  </Card>

  <div class="stats-section">
    <Card>
      <h2 class="stats-title">{t('System Statistics')}</h2>
      <div class="stats-grid">
        <div class="stat-item">
          <span class="stat-value">{installed.length}</span>
          <span class="stat-label">{t('Total Modules')}</span>
        </div>
        <div class="stat-item">
          <span class="stat-value">{enabled}</span>
          <span class="stat-label">{t('Enabled')}</span>
        </div>
        <div class="stat-item">
          <span class="stat-value">{new Set(installed.map((m) => m.category)).size}</span>
          <span class="stat-label">{t('Categories')}</span>
        </div>
      </div>
    </Card>
  </div>
</div>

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
    gap: 0.75rem;
  }

  .search-section {
    margin-bottom: 1.5rem;
  }

  .form-group {
    display: flex;
    flex-direction: column;
    gap: 0.25rem;
  }

  .form-label {
    font-size: 0.875rem;
    font-weight: 500;
    color: var(--color-gray-700);
  }

  .form-input {
    width: 100%;
    padding: 0.625rem 0.875rem;
    font-size: 0.875rem;
    border: 1px solid var(--color-gray-300);
    border-radius: 0.5rem;
    background: white;
    color: var(--color-gray-900);
  }

  .form-input:focus {
    outline: none;
    border-color: var(--color-primary-500);
    box-shadow: 0 0 0 3px var(--color-primary-100);
  }

  .modules-list {
    display: flex;
    flex-direction: column;
    gap: 1rem;
  }

  .category-section {
    border: 1px solid var(--color-gray-200);
    border-radius: 0.5rem;
    overflow: hidden;
  }

  .category-header {
    width: 100%;
    padding: 0.75rem 1rem;
    background: var(--color-gray-50);
    border: none;
    cursor: pointer;
    display: flex;
    align-items: center;
    justify-content: space-between;
    text-align: left;
  }

  .category-header:hover {
    background: var(--color-gray-100);
  }

  .category-title {
    display: flex;
    align-items: center;
    gap: 0.75rem;
  }

  .category-icon {
    width: 1rem;
    color: var(--color-gray-500);
  }

  .category-name {
    font-weight: 600;
    color: var(--color-gray-900);
  }

  .category-modules {
    padding: 1rem;
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(280px, 1fr));
    gap: 1rem;
    background: white;
  }

  .module-card {
    border: 1px solid var(--color-gray-200);
    border-radius: 0.5rem;
    padding: 1rem;
    cursor: pointer;
    transition: all 0.2s;
  }

  .module-card:hover {
    border-color: var(--color-primary-300);
    box-shadow: 0 2px 8px rgba(0, 0, 0, 0.1);
  }

  .module-header {
    display: flex;
    justify-content: space-between;
    align-items: flex-start;
    margin-bottom: 0.5rem;
  }

  .module-info {
    display: flex;
    align-items: baseline;
    gap: 0.5rem;
  }

  .module-name {
    font-size: 1rem;
    font-weight: 600;
    color: var(--color-gray-900);
    margin: 0;
  }

  .module-version {
    font-size: 0.75rem;
    color: var(--color-gray-500);
  }

  .module-description {
    font-size: 0.875rem;
    color: var(--color-gray-600);
    margin: 0 0 0.5rem 0;
    line-height: 1.5;
  }

  .module-author {
    font-size: 0.75rem;
    color: var(--color-gray-400);
  }

  .empty-state {
    text-align: center;
    padding: 2rem;
    color: var(--color-gray-500);
  }

  .stats-section {
    margin-top: 1.5rem;
  }

  .stats-title {
    font-size: 1rem;
    font-weight: 600;
    color: var(--color-gray-900);
    margin: 0 0 1rem 0;
  }

  .stats-grid {
    display: grid;
    grid-template-columns: repeat(3, 1fr);
    gap: 1rem;
  }

  .stat-item {
    text-align: center;
    padding: 1rem;
  }

  .stat-value {
    display: block;
    font-size: 2rem;
    font-weight: 700;
    color: var(--color-gray-900);
  }

  .stat-label {
    font-size: 0.875rem;
    color: var(--color-gray-500);
  }

  @media (max-width: 640px) {
    .page-header {
      flex-direction: column;
      gap: 1rem;
    }

    .header-actions {
      width: 100%;
      justify-content: flex-start;
    }

    .stats-grid {
      grid-template-columns: 1fr;
    }

    .category-modules {
      grid-template-columns: 1fr;
    }
  }
</style>
