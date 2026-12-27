import { derived, type Readable } from 'svelte/store';
import { currentUser } from './auth';

/** Whether a role's permissions, which may contain wildcards, include a permission. */
export function grants(permissions: string[], permission: string): boolean {
  const [module, action] = permission.split(':');
  return ['*', permission, `${module}:*`, `*:${action}`].some((p) => permissions.includes(p));
}

/** Asks for one or more permissions of the signed-in person: `$can('client:write')`. */
export const can: Readable<(...permissions: string[]) => boolean> = derived(currentUser, (user) => (...permissions: string[]) => permissions.every((p) => grants(user?.permissions ?? [], p)));

/** The same for one permission, as a store. */
export const may = (permission: string) => derived(can, (check) => check(permission));
