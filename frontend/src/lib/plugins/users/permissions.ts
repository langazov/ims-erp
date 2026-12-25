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
  client: 'Clients',
  product: 'Products',
  inventory: 'Inventory',
  warehouse: 'Warehouses',
  order: 'Orders',
  invoice: 'Invoices',
  payment: 'Payments',
  purchase: 'Bills and suppliers',
  document: 'Documents',
  analytics: 'Reports',
  user: 'Users and roles',
  company: 'Company details'
};

const actionNames: Record<string, string> = { read: 'View', write: 'Create and edit', delete: 'Delete' };

/** Actions that mean something else than their name says. */
const special: Record<string, string> = { 'payment:delete': 'Refund and cancel', 'purchase:delete': 'Approve, pay and delete' };

/** Builds the rows of the permission lists from what the server knows. */
export function permissionModules(list: { modules: string[]; actions: string[] }): PermissionModule[] {
  return list.modules.map((module) => {
    const name = names[module] ?? module;
    return {
      id: module,
      name,
      permissions: list.actions.map((action) => {
        const id = `${module}:${action}`;
        const label = special[id] ?? actionNames[action] ?? action;
        return { id, name: label, description: `${label} ${name.toLowerCase()}` };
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
  const options = (await getRoles()).map((role) => ({ value: role.name, label: role.isSystem ? role.name[0].toUpperCase() + role.name.slice(1) : role.name }));
  return all === undefined ? options : [{ value: '', label: all }, ...options];
}
