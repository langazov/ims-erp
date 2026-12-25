import type { Activity } from '../api/activity';

const icons: Record<string, string> = {
  client: '👤',
  product: '🏷️',
  inventory: '📦',
  warehouse: '🏭',
  order: '🛒',
  invoice: '📄',
  payment: '💳',
  document: '📁',
  bill: '📥',
  supplier: '🚚',
  user: '👥'
};

const pages: Record<string, string> = {
  client: '/clients/',
  product: '/products/',
  warehouse: '/warehouse/',
  order: '/orders/',
  invoice: '/invoices/',
  payment: '/payments/',
  document: '/documents/',
  bill: '/bills/',
  supplier: '/suppliers/'
};

/** Actions on something else than the module's own records. Their name does not lead to a page. */
const special: Record<string, string> = {
  'warehouse:operation_created': 'New operation in warehouse',
  'warehouse:operation_completed': 'Operation completed:',
  'user:role_created': 'Role created:',
  'user:role_updated': 'Role updated:',
  'user:role_deleted': 'Role deleted:',
  'client:imported': 'Import:',
  'client:bulk_updated': 'Bulk change:',
  'inventory:stock_added': 'Stock added:',
  'inventory:reserved': 'Stock reserved:',
  'inventory:adjusted': 'Stock adjusted:'
};

/** One line about an entry of the activity log, e.g. "Order ORD-1 confirmed". */
export function describe(entry: Pick<Activity, 'module' | 'action' | 'entityName' | 'detail'>): string {
  const detail = entry.detail ? ` (${entry.detail})` : '';
  const text = special[`${entry.module}:${entry.action}`];
  if (text) return `${text} ${entry.entityName}${detail}`;
  const module = entry.module.charAt(0).toUpperCase() + entry.module.slice(1);
  return `${module} ${entry.entityName} ${entry.action.replace(/_/g, ' ')}${detail}`;
}

export function activityIcon(module: string): string {
  return icons[module] ?? '•';
}

/** The page of the changed record, or an empty string if there is none. */
export function activityUrl(entry: Pick<Activity, 'module' | 'action' | 'entityId'>): string {
  const page = pages[entry.module];
  if (!page || entry.action === 'deleted' || special[`${entry.module}:${entry.action}`] || /^[0-]*$/.test(entry.entityId)) return '';
  return page + entry.entityId;
}
