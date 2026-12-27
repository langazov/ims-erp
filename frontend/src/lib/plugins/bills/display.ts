import { locale, value } from '$lib/i18n';
import type { Bill } from '$lib/shared/api/bills';
import { currentUser } from '$lib/shared/stores/auth';
import { grants } from '$lib/plugins/users/permissions';
import { derived } from 'svelte/store';

const may = (permission: string) => derived(currentUser, (user) => grants(user?.permissions ?? [], permission));
export const canEdit = may('purchase:write');
/** Approving, paying and the bank accounts of suppliers */
export const canApprove = may('purchase:delete');

export const money = (value: number, currency: string): string => new Intl.NumberFormat(locale, { style: 'currency', currency }).format(value);

export const day = (value: string | null): string => (value ? new Date(value).toLocaleDateString(locale, { year: 'numeric', month: 'short', day: 'numeric', timeZone: 'UTC' }) : '—');

export const today = (): string => new Date().toLocaleDateString('sv-SE');

export function badge(bill: Pick<Bill, 'status' | 'overdue'>): { variant: 'blue' | 'green' | 'red' | 'yellow' | 'gray'; label: string } {
  if (bill.overdue) return { variant: 'red', label: `${value(bill.status, 'f')}, ${value('overdue', 'f')}` };
  return { variant: ({ received: 'yellow', approved: 'blue', paid: 'green', rejected: 'gray' } as const)[bill.status], label: value(bill.status, 'f') };
}
