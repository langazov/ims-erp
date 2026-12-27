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
  time: t('Time tracking'),
  document: t('Documents'),
  analytics: t('Reports'),
  user: t('Users and roles'),
  company: t('Company details')
};

const actionNames: Record<string, string> = { read: t('View'), write: t('Create and edit'), delete: t('Delete##permission') };

/** Actions that mean something else than their name says. */
const special: Record<string, string> = { 'payment:delete': t('Refund and cancel'), 'purchase:delete': t('Approve, pay and delete'), 'time:write': t('Enter own time'), 'time:delete': t('Manage, approve and invoice') };

/** Builds the rows of the permission lists from what the server knows. */
export function permissionModules(list: { modules: string[]; actions: string[] }): PermissionModule[] {
  return list.modules.map((module) => {
    const name = names[module] ?? module;
    return {
      id: module,
      name,
      permissions: list.actions.map((action) => {
        const id = `${module}:${action}`;
        const text = special[id] ?? actionNames[action] ?? action;
        return { id, name: text, description: t('{0} {1}', text, name.toLowerCase()) };
      })
    };
  });
}

/** Whether a role's permissions, which may contain wildcards, include a permission. */
export function grants(permissions: string[], permission: string): boolean {
  const [module, action] = permission.split(':');
  return ['*', permission, `${module}:*`, `*:${action}`].some((p) => permissions.includes(p));
}

/** Roles for a select box: the built-in ones and those of this organisation. */
export async function roleOptions(all?: string): Promise<Option[]> {
  const options = (await getRoles()).map((role) => ({ value: role.name, label: role.isSystem ? label(role.name) : role.name }));
  return all === undefined ? options : [{ value: '', label: all }, ...options];
}
