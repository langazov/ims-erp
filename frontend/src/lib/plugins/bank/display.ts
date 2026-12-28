import { locale, t } from '$lib/i18n';
import type { BankCategory, BankMatch, BankSuggestion, MatchKind } from '$lib/shared/api/bank';

export const money = (amount: number, currency: string): string => new Intl.NumberFormat(locale, { style: 'currency', currency }).format(amount);

/** Days of the bank have no time zone. */
export const day = (value: string): string => new Date(value).toLocaleDateString(locale, { year: 'numeric', month: 'short', day: 'numeric', timeZone: 'UTC' });

/** An IBAN in groups of four, as it is printed. */
export const iban = (value: string): string => value.replace(/(.{4})(?=.)/g, '$1 ');

export const categories: Record<BankCategory, string> = {
  fee: t('Bank fee'),
  tax: t('Taxes and social security'),
  salary: t('Salary##bank'),
  transfer: t('Transfer between own accounts'),
  other: t('Something else')
};

const kinds: Record<MatchKind, string> = { invoice: t('Invoice'), payment: t('Payment'), bill: t('Bill##purchase'), payout: t('Stripe payout'), other: '' };

/** What a transaction is or could be matched with. */
export const target = (match: Pick<BankMatch | BankSuggestion, 'kind' | 'label' | 'category'>): string =>
  match.category ? categories[match.category] : `${kinds[match.kind]} ${match.label}`;

const pages: Partial<Record<MatchKind, string>> = { invoice: '/invoices', payment: '/payments', bill: '/bills', payout: '/payments/payouts' };

export const link = (match: Pick<BankMatch, 'kind' | 'targetId'>): string => (pages[match.kind] ? `${pages[match.kind]}/${match.targetId}` : '');

/** Why a match is suggested. */
export const reasons = (s: BankSuggestion): string[] =>
  [s.numberFound && t('Number in the text'), s.sameAmount && t('Same amount'), s.knownIban && t('Known IBAN')].filter((text) => text !== false);
