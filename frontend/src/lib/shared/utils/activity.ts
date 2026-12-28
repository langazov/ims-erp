import { label, server, t, value } from '$lib/i18n';
import type { Activity } from '../api/activity';

const icons: Record<string, string> = {
  client: 'clients',
  product: 'products',
  inventory: 'inventory',
  warehouse: 'warehouse',
  order: 'orders',
  invoice: 'invoices',
  payment: 'payments',
  bank: 'bank',
  document: 'documents',
  bill: 'bills',
  supplier: 'suppliers',
  time: 'time',
  project: 'projects',
  position: 'positions',
  user: 'users'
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
  supplier: '/suppliers/',
  project: '/time/projects/'
};

/** Actions on something else than the module's own records. Their name does not lead to a page. */
const special: Record<string, string> = {
  'warehouse:operation_created': t('New operation in warehouse'),
  'warehouse:operation_completed': t('Operation completed:'),
  'user:role_created': t('Role created:'),
  'user:role_updated': t('Role updated:'),
  'user:role_deleted': t('Role deleted:'),
  'user:signed_in': t('Signed in with IMS Authy:'),
  'user:emergency_sign_in': t('The emergency administrator signed in:'),
  'user:linked': t('Linked to an IMS Authy account:'),
  'user:unlinked': t('Separated from the IMS Authy account:'),
  'user:link_requested': t('An IMS Authy account asks to be linked to'),
  'user:access_changed': t('Access changed in IMS Authy:'),
  'client:imported': t('Import:'),
  'client:bulk_updated': t('Bulk change:'),
  'time:approved': t('Time approved:'),
  'time:rejected': t('Time rejected:'),
  'time:reopened': t('Approval of time taken back:'),
  'time:released': t('Time can be invoiced again:'),
  'payment:stripe_event_retried': t('Message from Stripe tried again:'),
  'payment:stripe_compared': t('Payments compared with'),
  'bank:imported': t('Bank statement imported for account'),
  'bank:matched': t('Bank transaction matched with'),
  'bank:unmatched': t('Match of a bank transaction undone:'),
  'bank:auto_match_on': t('Automatic matching switched on for account'),
  'bank:auto_match_off': t('Automatic matching switched off for account'),
  'inventory:stock_added': t('Stock added:'),
  'inventory:reserved': t('Stock reserved:'),
  'inventory:adjusted': t('Stock adjusted:')
};

/** One line about an entry of the activity log, e.g. "Order ORD-1 confirmed". */
export function describe(entry: Pick<Activity, 'module' | 'action' | 'entityName' | 'detail'>): string {
  const detail = entry.detail ? ` (${server(entry.detail)})` : '';
  const text = special[`${entry.module}:${entry.action}`];
  if (text) return `${text} ${server(entry.entityName)}${detail}`;
  return t('{0} {1} {2}', label(entry.module), entry.entityName, value(`action:${entry.action}`).replace('action:', '')) + detail;
}

/** The name of an icon, see Icon.svelte */
export function activityIcon(module: string): string {
  return icons[module] ?? 'other';
}

/** The page of the changed record, or an empty string if there is none. */
export function activityUrl(entry: Pick<Activity, 'module' | 'action' | 'entityId'>): string {
  const page = pages[entry.module];
  if (!page || entry.action === 'deleted' || special[`${entry.module}:${entry.action}`] || /^[0-]*$/.test(entry.entityId)) return '';
  return page + entry.entityId;
}
