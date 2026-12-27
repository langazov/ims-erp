import { locale } from '$lib/i18n';
import type { Payment, PaymentStatus } from '$lib/shared/api/payments';

type Variant = 'green' | 'yellow' | 'red' | 'gray' | 'blue';

export const money = (amount: number, currency: string): string => new Intl.NumberFormat(locale, { style: 'currency', currency }).format(amount);

export const day = (value: string | null): string => (value ? new Date(value).toLocaleDateString(locale, { year: 'numeric', month: 'short', day: 'numeric' }) : '—');

export const moment = (value: string | null): string =>
  value ? new Date(value).toLocaleString(locale, { year: 'numeric', month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit' }) : '—';

/** What is left of a payment after refunds and lost disputes. */
export const kept = (p: Pick<Payment, 'amount' | 'refundedAmount' | 'lostAmount'>): number =>
  Math.max(0, Number((p.amount - (p.refundedAmount || 0) - (p.lostAmount || 0)).toFixed(2)));

/** Money that arrived. */
export const received = (p: Payment): number => (p.status === 'completed' ? kept(p) : 0);
/** Money still on its way. Failed, cancelled and refunded payments count for nothing. */
export const onItsWay = (p: Payment): number => (p.status === 'pending' || p.status === 'processing' ? p.amount : 0);

/** Adds up amounts without mixing currencies. Zeros are left out. */
export function totals<T>(rows: T[], amount: (row: T) => number, currency: (row: T) => string): Record<string, number> {
  const result: Record<string, number> = {};
  for (const row of rows) {
    if (amount(row)) result[currency(row)] = Number(((result[currency(row)] ?? 0) + amount(row)).toFixed(2));
  }
  return result;
}

export const amounts = (perCurrency: Record<string, number>): string =>
  Object.entries(perCurrency).map(([currency, amount]) => money(amount, currency)).join(' + ') || '—';

export const statusVariant = (status: PaymentStatus): Variant =>
  (({ completed: 'green', pending: 'yellow', processing: 'blue', failed: 'red' }) as Record<string, Variant>)[status] ?? 'gray';

/** For refunds, disputes and payouts, as Stripe names their states. */
export function stripeVariant(status: string): Variant {
  if (['succeeded', 'paid', 'won', 'warning_closed', 'prevented'].includes(status)) return 'green';
  if (['failed', 'lost', 'needs_response', 'warning_needs_response', 'appeal_needs_response'].includes(status)) return 'red';
  return status === 'canceled' ? 'gray' : 'yellow';
}

export const disputeOver = (status: string): boolean => ['won', 'lost', 'warning_closed', 'prevented'].includes(status);
