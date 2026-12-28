import { label, t } from '$lib/i18n';
import type { Option } from '$lib/shared/utils/options';
import { getRoles } from '$lib/shared/api/users';

export interface Permission {
  id: string;
  name: string;
  description: string;
}

export interface PermissionModule {
  id: string;
  name: string;
  permissions: Permission[];
}

const names: Record<string, string> = {
  client: t('Clients'),
  product: t('Products'),
  inventory: t('Inventory'),
  warehouse: t('Warehouses'),
  order: t('Orders'),
  invoice: t('Invoices'),
  payment: t('Payments'),
  purchase: t('Bills and suppliers'),
  bank: t('Bank'),
  time: t('Time tracking'),
  document: t('Documents'),
  analytics: t('Reports'),
  user: t('Users and roles'),
  company: t('Company details')
};

const actionNames: Record<string, string> = { read: t('View'), write: t('Create and edit'), delete: t('Delete##permission') };

/** Actions that mean something else than their name says, or exist in one module only. */
const special: Record<string, string> = {
  'client:credit': t('Change credit limits'),
  'product:cost': t('See cost prices'),
  'inventory:approve': t('Correct stock and approve corrections'),
  'invoice:issue': t('Issue and send'),
  'invoice:credit': t('Create credit notes'),
  'payment:refund': t('Refund'),
  'payment:stripe': t('Manage the Stripe connection'),
  'purchase:approve': t('Approve, and change bank accounts'),
  'purchase:pay': t('Mark as paid'),
  'bank:view': t('See balances and transactions'),
  'bank:match': t('Import statements and match transactions'),
  'time:write': t('Enter own time'),
  'time:approve': t('Approve everyone\'s time'),
  'time:manage': t('Manage projects, rates and billing')
};

/** Builds the rows of the permission lists from what the server knows. */
export function permissionModules(list: { modules: { name: string; actions: string[] }[] }): PermissionModule[] {
  return list.modules.map((module) => {
    const name = names[module.name] ?? module.name;
    return {
      id: module.name,
      name,
      permissions: module.actions.map((action) => {
        const id = `${module.name}:${action}`;
        const text = special[id] ?? actionNames[action] ?? action;
        return { id, name: text, description: t('{0} {1}', text, name.toLowerCase()) };
      })
    };
  });
}

/** What a permission allows, with its module: "Invoices: Issue and send". */
export function permissionName(id: string): string {
  const [module, action] = id.split(':');
  return `${names[module] ?? module}: ${special[id] ?? actionNames[action] ?? action}`;
}

/** Roles for a select box: the built-in ones and those of this organisation. */
export async function roleOptions(all?: string): Promise<Option[]> {
  const options = (await getRoles()).map((role) => ({ value: role.name, label: role.isSystem ? label(role.name) : role.name }));
  return all === undefined ? options : [{ value: '', label: all }, ...options];
}
