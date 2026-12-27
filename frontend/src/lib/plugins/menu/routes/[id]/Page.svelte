<script lang="ts">
  import { t, value } from '$lib/i18n';
  import { getContext } from 'svelte';
  import { goto, page } from '$lib/router';
  import { mayOpen } from '$lib/router/permissions';
  import type { Core } from '$lib/core';
  import Button from '$lib/shared/components/forms/Button.svelte';
  import Card from '$lib/shared/components/layout/Card.svelte';
  import Badge from '$lib/shared/components/display/Badge.svelte';
  import { categoryNames, moduleInfo } from '../../stores';
  import { statusVariant } from '../../status';

  const core = getContext<Core>('core');
  const plugins = core.registry.getStore();

  $: plugin = $plugins && core.registry.getAll().find((p) => p.manifest.id === $page.params.id);
  $: module = plugin ? moduleInfo(plugin) : null;

  $: home = module ? module.route || `/${module.id}` : '';

  function navigateToModule() {
    goto(home);
  }
</script>

<svelte:head>
  <title>{module ? module.name : t('Module')} | ERP System</title>
</svelte:head>

<div class="page-container">
  {#if !module}
    <div class="error-container">
      <p>{t('Module not found')}</p>
      <Button variant="secondary" on:click={() => goto('/modules')}>
        {t('Back to Modules')}
      </Button>
    </div>
  {:else}
    <div class="page-header">
      <div class="header-content">
        <div class="header-nav">
          <Button variant="ghost" size="sm" on:click={() => goto('/modules')}>
            {t('← Back to Modules')}
          </Button>
        </div>
        <h1 class="page-title">{module.name}</h1>
        <div class="header-meta">
          <Badge variant={statusVariant(module.status)}>
            {value(module.status)}
          </Badge>
          <span class="meta-item">v{module.version}</span>
          <span class="meta-item">{t('Category: {0}', categoryNames[module.category] ?? module.category)}</span>
        </div>
      </div>
      <div class="header-actions">
        {#if $mayOpen(home)}
          <Button variant="primary" on:click={navigateToModule}>
            {t('Open Module')}
          </Button>
        {/if}
      </div>
    </div>

    <div class="content-grid">
      <Card>
        <h2 class="card-title">{t('Module Information')}</h2>
        <dl class="info-list">
          <div class="info-item">
            <dt>{t('Module ID')}</dt>
            <dd>{module.id}</dd>
          </div>
          <div class="info-item">
            <dt>{t('Name')}</dt>
            <dd>{module.name}</dd>
          </div>
          <div class="info-item">
            <dt>{t('Version')}</dt>
            <dd>{module.version}</dd>
          </div>
          <div class="info-item">
            <dt>{t('Category')}</dt>
            <dd>{categoryNames[module.category] ?? module.category}</dd>
          </div>
          <div class="info-item">
            <dt>{t('Status')}</dt>
            <dd>
              <Badge variant={statusVariant(module.status)}>
                {value(module.status)}
              </Badge>
            </dd>
          </div>
          <div class="info-item">
            <dt>{t('Priority')}</dt>
            <dd>{module.priority}</dd>
          </div>
          {#if module.author}
            <div class="info-item">
              <dt>{t('Author')}</dt>
              <dd>{module.author}</dd>
            </div>
          {/if}
        </dl>
      </Card>

      <Card>
        <h2 class="card-title">{t('Description')}</h2>
        <p class="description">{module.description}</p>
      </Card>

      <Card>
        <h2 class="card-title">{t('Route')}</h2>
        <div class="route-info">
          <code class="route-code">{module.route || '/' + module.id}</code>
          {#if $mayOpen(home)}
            <Button variant="secondary" size="sm" on:click={navigateToModule}>
              {t('Navigate')}
            </Button>
          {/if}
        </div>
      </Card>

    </div>
  {/if}
</div>

<style>
  .page-container {
    padding: 1.5rem;
    max-width: 1000px;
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

  .info-list {
    display: flex;
    flex-direction: column;
    gap: 0.75rem;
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

  .description {
    color: var(--color-gray-700);
    line-height: 1.6;
    margin: 0;
  }

  .route-info {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 1rem;
  }

  .route-code {
    background: var(--color-gray-100);
    padding: 0.5rem 0.75rem;
    border-radius: 0.375rem;
    font-size: 0.875rem;
    color: var(--color-gray-800);
  }

  .actions-list {
    display: flex;
    flex-direction: column;
    gap: 0.75rem;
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
      justify-content: flex-start;
    }
  }
</style>
