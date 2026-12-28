<script lang="ts">
  import { t } from '$lib/i18n';
  import { page } from '$lib/router';
  import { derived } from 'svelte/store';

  interface BreadcrumbItem {
    label: string;
    href: string;
    isLast: boolean;
    /** The number of a record says little on its own */
    isRecord?: boolean;
  }

  // Route label mappings
  const routeLabels: Record<string, string> = {
    '': t('Home'),
    'dashboard': t('Dashboard'),
    'clients': t('Clients'),
    'users': t('Users'),
    'products': t('Products'),
    'inventory': t('Inventory'),
    'warehouse': t('Warehouse'),
    'orders': t('Orders'),
    'invoices': t('Invoices'),
    'payments': t('Payments'),
    'bank': t('Bank'),
    'bills': t('Bills'),
    'suppliers': t('Suppliers'),
    'time': t('Time Tracking'),
    'approvals': t('Approval'),
    'projects': t('Projects'),
    'positions': t('Positions'),
    'billing': t('Invoicing'),
    'reports': t('Statistics'),
    'vat-ledger': t('Purchase Ledger'),
    'documents': t('Documents'),
    'settings': t('Settings'),
    'profile': t('Profile'),
    'modules': t('Modules'),
    'bulk': t('Bulk'),
    'merge': t('Merge'),
    'import': t('Import'),
    'addresses': t('Addresses'),
    'credit': t('Credit'),
    'roles': t('Roles'),
    'permissions': t('Permissions'),
    'categories': t('Categories'),
    'pricing': t('Pricing'),
    'variants': t('Variants'),
    'items': t('Items'),
    'adjustments': t('Adjustments'),
    'reservations': t('Reservations'),
    'cycle-counts': t('Cycle Counts'),
    'transactions': t('Transactions'),
    'locations': t('Locations'),
    'operations': t('Operations'),
    'reconcile': t('Reconcile'),
    'payouts': t('Payouts'),
    'disputes': t('Disputes'),
    'upload': t('Upload'),
    'search': t('Search'),
    'new': t('New'),
    'edit': t('Edit'),
    'details': t('Details'),
    'notifications': t('Notifications'),
  };

  function formatLabel(segment: string): string {
    // Check if it's a UUID or ID
    if (/^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i.test(segment)) {
      return t('Details');
    }
    // Check if it's a numeric ID
    if (/^\d+$/.test(segment)) {
      return `#${segment}`;
    }
    // Return mapped label or capitalize
    return routeLabels[segment] || segment.charAt(0).toUpperCase() + segment.slice(1);
  }

  const breadcrumbs = derived(page, ($page): BreadcrumbItem[] => {
    const path = $page.url.pathname;
    
    // Skip for root and auth pages
    if (path === '/' || path === '/dashboard' || path.startsWith('/login') || path.startsWith('/register')) {
      return [];
    }

    const segments = path.split('/').filter(Boolean);
    const items: BreadcrumbItem[] = [
      { label: t('Home'), href: '/dashboard', isLast: segments.length === 0 }
    ];

    let currentPath = '';
    segments.forEach((segment, index) => {
      currentPath += `/${segment}`;
      items.push({
        label: formatLabel(segment),
        href: currentPath,
        isLast: index === segments.length - 1,
        isRecord: /\d/.test(segment)
      });
    });

    return items;
  });
</script>

{#if $breadcrumbs.length > 0}
  <nav class="breadcrumb" aria-label={t('Breadcrumb')}>
    <ol class="breadcrumb-list">
      {#each $breadcrumbs as item, index}
        <li class="breadcrumb-item" class:here={index === $breadcrumbs.findLastIndex((other) => !other.isRecord)}>
          {#if item.isLast}
            <span class="breadcrumb-current" aria-current="page">
              {item.label}
            </span>
          {:else}
            <a href={item.href} class="breadcrumb-link">
              {#if index === 0}
                <svg class="home-icon" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                  <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M3 12l2-2m0 0l7-7 7 7M5 10v10a1 1 0 001 1h3m10-11l2 2m-2-2v10a1 1 0 01-1 1h-3m-6 0a1 1 0 001-1v-4a1 1 0 011-1h2a1 1 0 011 1v4a1 1 0 001 1m-6 0h6" />
                </svg>
              {:else}
                {item.label}
              {/if}
            </a>
          {/if}
          {#if !item.isLast}
            <svg class="separator" fill="none" stroke="currentColor" viewBox="0 0 24 24">
              <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M9 5l7 7-7 7" />
            </svg>
          {/if}
        </li>
      {/each}
    </ol>
  </nav>
{/if}

<style>
  .breadcrumb { min-width: 0; font-size: 0.9375rem; }
  .breadcrumb-list { display: flex; align-items: center; gap: 0.375rem; margin: 0; padding: 0; list-style: none; }
  .breadcrumb-item { display: flex; align-items: center; gap: 0.375rem; white-space: nowrap; }
  .breadcrumb-link { color: var(--muted); }
  .breadcrumb-link:hover { color: var(--link); text-decoration: underline; }
  .home-icon { width: 1.125rem; height: 1.125rem; }
  .separator { width: 0.875rem; height: 0.875rem; flex-shrink: 0; color: var(--faint); }
  .breadcrumb-current { color: var(--ink); font-weight: 600; }

  /* In a narrow window only the current place is named; the menu leads to the others */
  @media (max-width: 1023px) {
    .breadcrumb-item:not(.here), .separator { display: none; }
    .breadcrumb-item { color: var(--ink); font-weight: 600; white-space: normal; line-height: 1.15; }
    .breadcrumb-link { color: inherit; }
  }
</style>
