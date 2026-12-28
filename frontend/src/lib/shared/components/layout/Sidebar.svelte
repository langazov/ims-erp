<script lang="ts">
  import { t } from '$lib/i18n';
  import { page } from '$lib/router';
  import { goto } from '$lib/router';
  import { homePage, mayOpen } from '$lib/router/permissions';
  import { getContext, onMount, onDestroy } from 'svelte';
  import { type Writable } from 'svelte/store';
  import type { Core, PluginInstance, PluginManifestEntry } from '$lib/core';
  import Icon from '$lib/shared/components/display/Icon.svelte';
  import { PanelLeftClose, PanelLeftOpen, X } from 'lucide-svelte';

  /** Only the icons, chosen by the user or by a window of medium width */
  export let collapsed = false;
  /** Whether the menu covers the page on a phone */
  export let open = false;
  export let pluginManifests: PluginManifestEntry[] = [];

  const core = getContext<Core>('core');
  const pluginsLoaded = getContext<Writable<boolean>>('pluginsLoaded');

  interface NavItem {
    id: string;
    label: string;
    path: string;
    priority: number;
  }

  interface Category {
    name: string;
    priority: number;
    items: NavItem[];
  }

  let navItems: NavItem[] = [];
  let categories: Category[] = [];
  let currentPath = '/dashboard';
  let unsubscribe: (() => void) | null = null;

  // The menu closes when it has led somewhere
  const stopPage = page.subscribe((p) => {
    if (p.url.pathname !== currentPath) open = false;
    currentPath = p.url.pathname;
  });

  /** The menu follows the work: what is sold, what is bought, what is in stock. */
  const GROUPS = [
    { name: '', items: ['dashboard'] },
    { name: t('Sales'), items: ['clients', 'orders', 'invoices', 'payments', 'bank'] },
    { name: t('Purchasing'), items: ['suppliers', 'bills'] },
    { name: t('Stock'), items: ['products', 'inventory', 'warehouse'] },
    { name: t('Work'), items: ['time', 'documents'] },
    { name: t('System'), items: ['users', 'settings', 'menu'] }
  ];

  function getCategoryForModule(id: string): { name: string; priority: number; order: number } {
    const index = GROUPS.findIndex((group) => group.items.includes(id));
    if (index < 0) return { name: t('Other'), priority: GROUPS.length + 1, order: 0 };
    return { name: GROUPS[index].name, priority: index + 1, order: GROUPS[index].items.indexOf(id) };
  }

  function buildNavFromPlugins(plugins: PluginInstance[]) {
    navItems = plugins
      .filter(p => p.status === 'enabled' || p.status === 'loaded')
      .map(p => {
        const category = getCategoryForModule(p.manifest.id);
        return {
          id: p.manifest.id,
          label: p.manifest.name,
          path: p.routes?.basePath || `/${p.manifest.id}`,
          priority: category.priority * 10 + category.order
        };
      })
      .sort((a, b) => a.priority - b.priority);
    buildCategories();
  }

  function buildNavFromManifests(manifests: PluginManifestEntry[]) {
    navItems = manifests
      .filter(m => m.enabled !== false)
      .map(m => {
        const category = getCategoryForModule(m.id);
        const name = t(m.id.charAt(0).toUpperCase() + m.id.slice(1));
        return {
          id: m.id,
          label: name,
          path: `/${m.id}`,
          priority: category.priority * 10 + category.order
        };
      })
      .sort((a, b) => a.priority - b.priority);
    buildCategories();
  }

  function buildCategories() {
    const categoryMap = new Map<string, Category>();
    for (const item of navItems) {
      const catInfo = getCategoryForModule(item.id);
      if (!categoryMap.has(catInfo.name)) {
        categoryMap.set(catInfo.name, { name: catInfo.name, priority: catInfo.priority, items: [] });
      }
      categoryMap.get(catInfo.name)!.items.push(item);
    }
    categories = Array.from(categoryMap.values()).sort((a, b) => a.priority - b.priority);
  }

  function updateNavItems() {
    if (!core) return;
    try {
      const plugins = core.registry.getAll();
      if (plugins && plugins.length > 0) buildNavFromPlugins(plugins);
    } catch (e) {
      console.warn('Registry not ready yet');
    }
  }

  function isActive(currentPath: string, path: string): boolean {
    if (path === '/dashboard') return currentPath === '/dashboard' || currentPath === '/';
    return currentPath === path || currentPath.startsWith(`${path}/`);
  }

  onMount(() => {
    unsubscribe = core.registry.getStore().subscribe(() => updateNavItems());
  });

  onDestroy(() => {
    stopPage();
    unsubscribe?.();
  });

  $: if (pluginManifests && pluginManifests.length > 0 && navItems.length === 0) {
    buildNavFromManifests(pluginManifests);
  }
  $: if ($pluginsLoaded && navItems.length === 0) updateNavItems();
</script>

{#if open}
  <button class="backdrop" aria-label={t('Close menu')} on:click={() => (open = false)}></button>
{/if}

<aside class="sidebar" class:collapsed class:open>
  <div class="brand">
    <button class="logo" on:click={() => goto($homePage)} title={t('Home')}>
      <span class="mark" aria-hidden="true"><i></i><i></i><i></i></span>
      <span class="logo-text">IMS ERP</span>
    </button>
    <button class="close" aria-label={t('Close menu')} on:click={() => (open = false)}><X size={20} /></button>
  </div>

  <nav class="sidebar-nav" aria-label={t('Main menu')}>
    {#each categories.map((category) => ({ ...category, items: category.items.filter((item) => $mayOpen(item.path)) })).filter((category) => category.items.length) as category (category.name)}
      {#if category.name}
        <div class="category-label">{category.name}</div>
      {/if}
      <ul class="nav-list">
        {#each category.items as item}
          <li>
            <button
              class="nav-button"
              class:active={isActive(currentPath, item.path)}
              aria-current={isActive(currentPath, item.path) ? 'page' : undefined}
              on:click={() => goto(item.path)}
              title={item.label}
            >
              <Icon name={item.id} />
              <span class="nav-label">{item.label}</span>
            </button>
          </li>
        {/each}
      </ul>
    {/each}
  </nav>

  <button class="collapse-button" on:click={() => (collapsed = !collapsed)} title={collapsed ? t('Expand sidebar') : t('Collapse sidebar')}>
    {#if collapsed}<PanelLeftOpen size={18} />{:else}<PanelLeftClose size={18} />{/if}
    <span class="nav-label">{t('Collapse')}</span>
  </button>
</aside>

<style>
  .sidebar {
    position: fixed;
    inset: 0 auto 0 0;
    z-index: 45;
    display: flex;
    flex-direction: column;
    width: var(--sidebar-width);
    background: var(--nav-bg);
    color: var(--nav-text);
  }

  .brand { display: flex; align-items: center; height: var(--topbar-height); padding: 0 0.75rem; flex-shrink: 0; }
  .logo { display: flex; align-items: center; gap: 0.75rem; flex: 1; padding: 0.5rem; border-radius: 0.375rem; }
  .logo-text { color: #fff; font-size: 1.125rem; font-weight: 800; white-space: nowrap; }
  /* Paving stones, laid in their running bond */
  .mark { display: grid; grid-template-columns: repeat(4, 6px); gap: 2px; flex-shrink: 0; }
  .mark i { height: 10px; background: var(--accent); border-radius: 1px; }
  .mark i:nth-child(1) { grid-column: 1 / span 2; }
  .mark i:nth-child(2) { grid-column: 3 / span 2; }
  .mark i:nth-child(3) { grid-column: 2 / span 2; }
  .close { display: none; padding: 0.5rem; }

  .sidebar-nav {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
    padding: 0.25rem 0.75rem 0.5rem;
    scrollbar-width: thin;
    scrollbar-color: rgb(255 255 255 / 0.25) transparent;
  }
  .category-label { padding: 0.5rem 0.625rem 0.125rem; color: var(--nav-label); font-size: 0.8125rem; line-height: 1.2; white-space: nowrap; }
  .nav-list { margin: 0; padding: 0; list-style: none; }

  .nav-button, .collapse-button {
    position: relative;
    display: flex;
    align-items: center;
    gap: 0.75rem;
    width: 100%;
    height: 2rem;
    padding: 0 0.625rem;
    border-radius: 0.25rem;
    font-size: 0.9375rem;
    font-weight: 500;
    text-align: left;
  }
  .nav-button:hover, .collapse-button:hover, .logo:hover, .close:hover { background: var(--nav-hover); color: #fff; }
  .nav-button.active { background: var(--nav-active); color: #fff; font-weight: 650; }
  .nav-button.active::before {
    content: '';
    position: absolute;
    inset: 0 auto 0 -0.75rem;
    width: 4px;
    background: var(--accent);
  }
  .nav-label { min-width: 0; line-height: 1.2; }
  .sidebar :focus-visible { outline-color: var(--accent); outline-offset: -2px; }

  .collapse-button { width: auto; margin: 0.25rem 0.75rem 0.5rem; flex-shrink: 0; color: var(--nav-label); }

  /* Icons only */
  @media (min-width: 768px) {
    .collapsed { width: var(--rail-width); }
    .collapsed :is(.logo-text, .nav-label) { display: none; }
    .collapsed .category-label { height: 1px; margin: 0.375rem 0.5rem; padding: 0; overflow: hidden; background: rgb(255 255 255 / 0.15); color: transparent; }
    .collapsed .category-label:first-child { display: none; }
    .collapsed :is(.nav-button, .collapse-button, .logo) { justify-content: center; padding-inline: 0; }
  }

  .backdrop { display: none; }
  @media (max-width: 767px) {
    .backdrop { display: block; position: fixed; inset: 0; z-index: 44; background: rgb(6 33 36 / 0.55); }
    .sidebar { width: min(18rem, 85vw); visibility: hidden; transform: translateX(-100%); transition: transform 0.2s ease, visibility 0s 0.2s; }
    .sidebar.open { visibility: visible; transform: none; transition-delay: 0s; }
    .nav-button { height: 2.75rem; }
    .collapse-button { display: none; }
    .close { display: block; }
  }
</style>
