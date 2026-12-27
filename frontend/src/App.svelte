<script lang="ts">
  import { t } from '$lib/i18n';
  import { onDestroy, setContext } from 'svelte';
  import { writable, type Writable } from 'svelte/store';
  import { createCore } from '$lib/core';
  import { getPluginManifests } from '$lib/plugins/manifests';
  import { goto, page, startRouter } from '$lib/router';
  import { homePage, mayOpen } from '$lib/router/permissions';
  import Sidebar from '$lib/shared/components/layout/Sidebar.svelte';
  import GlobalSearch from '$lib/shared/components/search/GlobalSearch.svelte';
  import ToastContainer from '$lib/shared/components/layout/ToastContainer.svelte';
  import QuickCreateMenu from '$lib/shared/components/layout/QuickCreateMenu.svelte';
  import Breadcrumb from '$lib/shared/components/layout/Breadcrumb.svelte';
  import HelpButton from '$lib/shared/components/layout/HelpButton.svelte';
  import { auth } from '$lib/shared/stores/auth';
  import ErrorPage from './pages/ErrorPage.svelte';

  const core = createCore();
  const pluginsLoaded: Writable<boolean> = writable(false);
  const pluginManifests = getPluginManifests();

  setContext('core', core);
  setContext('coreApi', core.api);
  setContext('pluginsLoaded', pluginsLoaded);
  setContext('messages', core.messages);
  setContext('routes', core.routes);
  setContext('state', core.state);
  setContext('events', core.events);

  let sidebarCollapsed = $state(false);
  let showGlobalSearch = $state(false);
  let loadingError = $state<Error | null>(null);
  let initializing = false;

  auth.init();
  const stopRouter = startRouter();

  // Re-runs on navigation and on sign-in, so plugins also load right after logging in
  $effect(() => {
    if ($page.isPublic) return;
    if (!$auth.isAuthenticated) {
      void goto('/login', { replaceState: true });
      return;
    }
    if ($page.url.pathname === '/dashboard' && $homePage !== '/dashboard') {
      void goto($homePage, { replaceState: true });
      return;
    }
    void initializePlugins();
  });

  async function initializePlugins() {
    if (initializing) return;
    initializing = true;
    try {
      await core.initialize(pluginManifests);
      pluginsLoaded.set(true);
    } catch (error) {
      console.error('[App] Failed to initialize plugins:', error);
      loadingError = error as Error;
    }
  }

  onDestroy(() => {
    stopRouter();
    void core.destroy();
  });

  function handleKeydown(event: KeyboardEvent) {
    if ((event.metaKey || event.ctrlKey) && event.key === 'k') {
      event.preventDefault();
      showGlobalSearch = true;
    }
  }
</script>

<svelte:window onkeydown={handleKeydown} />

{#snippet loading(message: string)}
  <div class="loading-container">
    <div class="loading-content">
      <div class="spinner"></div>
      <p>{message}</p>
    </div>
  </div>
{/snippet}

{#snippet currentPage()}
  <!-- Keyed by path so a page reloads its data when only the id in the URL changes -->
  {#key $page.url.pathname}
    {#if $page.route && !$page.isPublic && !$mayOpen($page.url.pathname)}
      <ErrorPage status={403} message={t('You do not have access to this page')} />
    {:else if $page.route}
      {#await $page.route.value()}
        <div class="page-loading" role="status">{t('Loading…')}</div>
      {:then module}
        <module.default />
      {:catch error}
        <ErrorPage status={500} message={error.message} />
      {/await}
    {:else}
      <ErrorPage status={404} />
    {/if}
  {/key}
{/snippet}

{#if $page.isPublic}
  {@render currentPage()}
{:else if loadingError}
  <div class="error-container">
    <div class="error-content">
      <h1>{t('Failed to Load Application')}</h1>
      <p>{loadingError.message}</p>
      <button onclick={() => window.location.reload()}>{t('Retry')}</button>
    </div>
  </div>
{:else if $auth.isAuthenticated && $pluginsLoaded}
  <div class="app-layout">
    <Sidebar bind:collapsed={sidebarCollapsed} {pluginManifests} />
    <main class="main-content" class:sidebar-collapsed={sidebarCollapsed}>
      <Breadcrumb />
      <div class="page-content">
        {@render currentPage()}
      </div>
    </main>
  </div>

  <GlobalSearch bind:isOpen={showGlobalSearch} />
  <ToastContainer position="top-right" />
  <QuickCreateMenu />

  <div class="fixed bottom-6 right-6 z-40">
    <HelpButton />
  </div>
{:else}
  {@render loading(t('Loading…'))}
{/if}

<style>
  :global(*, *::before, *::after) {
    box-sizing: border-box;
  }
  
  :global(body) {
    margin: 0;
    font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, Oxygen,
      Ubuntu, Cantarell, 'Fira Sans', 'Droid Sans', 'Helvetica Neue', sans-serif;
    -webkit-font-smoothing: antialiased;
    -moz-osx-font-smoothing: grayscale;
  }
  
  .app-layout {
    display: flex;
    min-height: 100vh;
  }
  
  .main-content {
    flex: 1;
    margin-left: 260px;
    transition: margin-left 0.3s ease;
    background: #f8fafc;
    min-height: 100vh;
  }
  
  .main-content.sidebar-collapsed {
    margin-left: 72px;
  }

  .page-content {
    padding: 0;
    min-height: calc(100vh - 60px); /* Account for breadcrumb */
  }
  
  .page-loading {
    padding: 3rem;
    text-align: center;
    color: #6b7280;
  }

  .loading-container,
  .error-container {
    display: flex;
    align-items: center;
    justify-content: center;
    min-height: 100vh;
    background: linear-gradient(135deg, #667eea 0%, #764ba2 100%);
  }
  
  .loading-content,
  .error-content {
    text-align: center;
    color: white;
  }
  
  .spinner {
    width: 48px;
    height: 48px;
    border: 4px solid rgba(255, 255, 255, 0.3);
    border-top-color: white;
    border-radius: 50%;
    margin: 0 auto 16px;
    animation: spin 1s linear infinite;
  }
  
  @keyframes spin {
    to {
      transform: rotate(360deg);
    }
  }
  
  .error-content h1 {
    margin: 0 0 8px;
    font-size: 24px;
  }
  
  .error-content p {
    margin: 0 0 16px;
    opacity: 0.9;
  }
  
  .error-content button {
    padding: 12px 24px;
    font-size: 16px;
    border: 2px solid white;
    background: transparent;
    color: white;
    border-radius: 8px;
    cursor: pointer;
    transition: all 0.2s;
  }
  
  .error-content button:hover {
    background: white;
    color: #764ba2;
  }
</style>
