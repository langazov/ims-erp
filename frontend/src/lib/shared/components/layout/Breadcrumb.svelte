<script lang="ts">
  import { t } from '$lib/i18n';
  import { page } from '$lib/router';
  import { derived } from 'svelte/store';

  interface BreadcrumbItem {
    label: string;
    href: string;
    isLast: boolean;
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
        isLast: index === segments.length - 1
      });
    });

    return items;
  });
</script>

{#if $breadcrumbs.length > 0}
  <nav class="breadcrumb" aria-label={t('Breadcrumb')}>
    <ol class="breadcrumb-list">
      {#each $breadcrumbs as item, index}
        <li class="breadcrumb-item" class:active={item.isLast}>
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
  .breadcrumb {
    padding: 0.75rem 1.5rem;
    background: white;
    border-bottom: 1px solid #e5e7eb;
  }

  .breadcrumb-list {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    list-style: none;
    margin: 0;
    padding: 0;
    flex-wrap: wrap;
  }

  .breadcrumb-item {
    display: flex;
    align-items: center;
    gap: 0.5rem;
  }

  .breadcrumb-link {
    display: flex;
    align-items: center;
    gap: 0.25rem;
    font-size: 0.875rem;
    font-weight: 500;
    color: #6b7280;
    text-decoration: none;
    transition: color 0.2s ease;
  }

  .breadcrumb-link:hover {
    color: #3b82f6;
  }

  .home-icon {
    width: 1rem;
    height: 1rem;
  }

  .separator {
    width: 1rem;
    height: 1rem;
    color: #d1d5db;
    flex-shrink: 0;
  }

  .breadcrumb-current {
    font-size: 0.875rem;
    font-weight: 600;
    color: #111827;
  }

  @media (max-width: 640px) {
    .breadcrumb {
      padding: 0.5rem 1rem;
    }

    .breadcrumb-list {
      gap: 0.25rem;
    }

    /* Hide middle items on mobile, show only first and last */
    .breadcrumb-item:not(:first-child):not(:last-child):not(.active) {
      display: none;
    }

  }
</style>
