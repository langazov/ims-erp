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
  import SectionNav from '$lib/shared/components/layout/SectionNav.svelte';
  import ToastContainer from '$lib/shared/components/layout/ToastContainer.svelte';
  import QuickCreateMenu from '$lib/shared/components/layout/QuickCreateMenu.svelte';
  import Breadcrumb from '$lib/shared/components/layout/Breadcrumb.svelte';
  import NotificationCenter from '$lib/shared/components/layout/NotificationCenter.svelte';
  import UserProfileDropdown from '$lib/shared/components/layout/UserProfileDropdown.svelte';
  import { Menu, Search } from 'lucide-svelte';
  import '$lib/shared/stores/theme'; // applies the saved theme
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

  // A window of medium width starts with icons only. The user's own choice for a wide one is kept.
  const roomy = window.matchMedia('(min-width: 1200px)');
  let sidebarCollapsed = $state(!roomy.matches || localStorage.getItem('sidebar') === 'collapsed');
  let sidebarOpen = $state(false);
  roomy.addEventListener('change', (event) => (sidebarCollapsed = !event.matches || localStorage.getItem('sidebar') === 'collapsed'));
  $effect(() => {
    if (roomy.matches) localStorage.setItem('sidebar', sidebarCollapsed ? 'collapsed' : 'full');
  });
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

  const shortcut = /Mac|iP(hone|ad)/.test(navigator.platform) ? '⌘K' : 'Ctrl K';

  function handleKeydown(event: KeyboardEvent) {
    if (event.key === 'Escape') sidebarOpen = false;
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
  <div class="app-layout" class:sidebar-collapsed={sidebarCollapsed}>
    <Sidebar bind:collapsed={sidebarCollapsed} bind:open={sidebarOpen} {pluginManifests} />
    <header class="topbar">
      <button class="icon-button menu-button" aria-label={t('Open menu')} aria-expanded={sidebarOpen} onclick={() => (sidebarOpen = true)}><Menu size={22} /></button>
      <div class="place"><Breadcrumb /></div>
      <button class="search" aria-label={t('Search')} onclick={() => (showGlobalSearch = true)}>
        <Search size={18} />
        <span>{t('Search')}</span>
        <kbd>{shortcut}</kbd>
      </button>
      <QuickCreateMenu />
      <NotificationCenter />
      <UserProfileDropdown />
    </header>
    <main class="main-content">
      <SectionNav />
      <div class="page-content">
        {@render currentPage()}
      </div>
    </main>
  </div>

  <GlobalSearch bind:isOpen={showGlobalSearch} />
  <ToastContainer position="top-right" />
{:else}
  {@render loading(t('Loading…'))}
{/if}

<style>
  .app-layout { --side: var(--sidebar-width); min-height: 100vh; padding-left: var(--side); }
  .app-layout.sidebar-collapsed { --side: var(--rail-width); }

  .topbar {
    position: sticky;
    top: 0;
    z-index: 40;
    display: flex;
    align-items: center;
    gap: 0.5rem;
    height: var(--topbar-height);
    padding: 0 1rem 0 1.5rem;
    background: var(--surface);
    border-bottom: 1px solid var(--line);
  }
  .place { flex: 1; min-width: 0; }

  .icon-button { display: grid; place-items: center; width: 2.25rem; height: 2.25rem; border-radius: 0.375rem; color: var(--ink-soft); }
  .icon-button:hover { background: var(--sunken); }
  .menu-button { display: none; }

  .search {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    width: 16rem;
    height: 2.25rem;
    padding: 0 0.5rem 0 0.75rem;
    border: 1px solid var(--line-strong);
    border-radius: 0.375rem;
    color: var(--muted);
    font-size: 0.9375rem;
  }
  .search:hover { border-color: var(--color-primary-500); color: var(--ink); }
  .search span { flex: 1; text-align: left; }
  .search kbd { padding: 0 0.375rem; border-radius: 0.25rem; background: var(--sunken); font-family: inherit; font-size: 0.8125rem; }

  .page-loading { padding: 3rem; text-align: center; color: var(--muted); }

  .loading-container, .error-container { display: grid; place-items: center; min-height: 100vh; padding: 1.5rem; background: var(--nav-bg); color: #fff; text-align: center; }
  .spinner { width: 40px; height: 40px; margin: 0 auto 1rem; border: 3px solid rgb(255 255 255 / 0.25); border-top-color: var(--accent); border-radius: 50%; animation: spin 1s linear infinite; }
  @keyframes spin { to { transform: rotate(360deg); } }
  .error-content h1 { margin: 0 0 0.5rem; font-size: 1.5rem; font-weight: 700; }
  .error-content p { margin: 0 0 1rem; }
  .error-content button { padding: 0.625rem 1.25rem; border-radius: 0.375rem; background: var(--accent); color: var(--nav-bg); font-weight: 650; }

  @media (max-width: 1023px) {
    .search { width: 2.25rem; padding: 0; justify-content: center; border-color: transparent; }
    .search span, .search kbd { display: none; }
  }
  @media (max-width: 767px) {
    .app-layout, .app-layout.sidebar-collapsed { --side: 0px; }
    .topbar { gap: 0.25rem; padding: 0 0.75rem; }
    .menu-button { display: grid; }
  }
</style>
