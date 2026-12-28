import { derived } from 'svelte/store';
import { can } from '$lib/shared/stores/permissions';
import { matchRoute } from './match';
import { pluginRoutes } from './routes';

/**
 * What a person needs to open each page: everything the page cannot work without.
 * The menu, quick create, search, links and the address bar all use this list.
 */
export const PAGE_PERMISSIONS: Record<string, string[]> = {
  '/dashboard': ['analytics:read'],
  '/modules': [],
  '/modules/[id]': [],
  '/settings': [],

  '/clients': ['client:read'],
  '/clients/new': ['client:read', 'client:write'],
  '/clients/import': ['client:read', 'client:write'],
  '/clients/bulk': ['client:read', 'client:write'],
  '/clients/merge': ['client:read', 'client:delete'],
  '/clients/[id]': ['client:read'],
  '/clients/[id]/edit': ['client:read', 'client:write'],
  '/clients/[id]/addresses': ['client:read'],
  '/clients/[id]/credit': ['client:read'],

  '/products': ['product:read'],
  '/products/new': ['product:read', 'product:write'],
  '/products/categories': ['product:read'],
  '/products/[id]': ['product:read'],
  '/products/[id]/edit': ['product:read', 'product:write'],
  '/products/[id]/pricing': ['product:read'],
  '/products/[id]/variants': ['product:read'],

  '/inventory': ['inventory:read'],
  '/inventory/items': ['inventory:read'],
  '/inventory/items/[id]': ['inventory:read'],
  '/inventory/adjustments': ['inventory:read'],
  '/inventory/adjustments/new': ['inventory:read', 'inventory:write'],
  '/inventory/cycle-counts': ['inventory:read'],
  '/inventory/reservations': ['inventory:read'],
  '/inventory/reservations/new': ['inventory:read', 'inventory:write'],
  '/inventory/transactions': ['inventory:read'],

  '/warehouse': ['warehouse:read'],
  '/warehouse/new': ['warehouse:read', 'warehouse:write'],
  '/warehouse/[id]': ['warehouse:read'],
  '/warehouse/[id]/edit': ['warehouse:read', 'warehouse:write'],
  '/warehouse/[id]/locations': ['warehouse:read'],
  '/warehouse/[id]/operations': ['warehouse:read'],
  '/warehouse/[id]/operations/new': ['warehouse:read', 'warehouse:write', 'product:read'],
  '/warehouse/[id]/operations/[operationId]': ['warehouse:read'],

  '/orders': ['order:read'],
  '/orders/new': ['order:read', 'order:write', 'client:read', 'product:read'],
  '/orders/[id]': ['order:read'],

  '/invoices': ['invoice:read'],
  '/invoices/new': ['invoice:read', 'invoice:write', 'client:read'],
  '/invoices/[id]': ['invoice:read'],
  '/invoices/[id]/edit': ['invoice:read', 'invoice:write', 'client:read'],

  '/payments': ['payment:read'],
  '/payments/new': ['payment:read', 'payment:write', 'invoice:read'],
  '/payments/reconcile': ['payment:read'],
  '/payments/payouts': ['payment:read'],
  '/payments/payouts/[id]': ['payment:read'],
  '/payments/disputes': ['payment:read'],
  '/payments/[id]': ['payment:read'],

  '/bank': ['bank:view'],
  '/bank/transactions': ['bank:view'],

  '/suppliers': ['purchase:read'],
  '/suppliers/new': ['purchase:read', 'purchase:write'],
  '/suppliers/[id]': ['purchase:read'],
  '/bills': ['purchase:read'],
  '/bills/new': ['purchase:read', 'purchase:write'],
  '/bills/vat-ledger': ['purchase:read'],
  '/bills/[id]': ['purchase:read'],
  '/bills/[id]/edit': ['purchase:read', 'purchase:write'],

  '/time': ['time:read'],
  '/time/approvals': ['time:read', 'time:approve'],
  '/time/projects': ['time:read'],
  '/time/projects/new': ['time:read', 'time:manage', 'client:read'],
  '/time/projects/[id]': ['time:read'],
  '/time/projects/[id]/edit': ['time:read', 'time:manage', 'client:read'],
  '/time/positions': ['time:read', 'time:manage'],
  '/time/billing': ['time:read', 'time:manage', 'invoice:read', 'invoice:write'],
  '/time/reports': ['time:read'],

  '/documents': ['document:read'],
  '/documents/upload': ['document:read', 'document:write'],
  '/documents/search': ['document:read'],
  '/documents/[id]': ['document:read'],

  '/users': ['user:read'],
  '/users/new': ['user:read', 'user:write'],
  '/users/authy': ['user:read'],
  '/users/roles': ['user:read'],
  '/users/permissions': ['user:read'],
  '/users/[id]': ['user:read'],
  '/users/[id]/edit': ['user:read', 'user:write']
};

/** Whether the signed-in person may open a page: `$mayOpen('/clients/new')`. An address without a page is not refused, so it shows "not found". */
export const mayOpen = derived(can, (check) => (path: string): boolean => {
  const pattern = matchRoute(pluginRoutes, path.split(/[?#]/)[0])?.route.pattern;
  return !pattern || check(...(PAGE_PERMISSIONS[pattern] ?? ['*']));
});

/** Entry pages of the modules, the first one that may be opened is the home page. */
const HOME = ['/dashboard', '/orders', '/invoices', '/inventory', '/bills', '/time', '/clients', '/products', '/warehouse', '/payments', '/time/projects', '/documents', '/users'];

export const homePage = derived(mayOpen, (open) => HOME.find(open) ?? '/settings');
