import { t } from '$lib/i18n';
import type { Bill, BillInput, LedgerAmounts, VatLedger } from '$lib/shared/api/bills';
import type { VatCategory } from '$lib/shared/api/invoices';
import { toCsv } from '$lib/shared/utils/files';

export interface VatRow {
  id: number;
  rate: number | null;
  category: VatCategory | '';
  taxable: number | null;
  tax: number | null;
}

export type BillForm = Omit<BillInput, 'vatBreakdown'> & { rows: VatRow[] };

const cents = (value: number) => Math.round((value + Number.EPSILON) * 100) / 100;

let nextId = 1;
export const newRow = (): VatRow => ({ id: nextId++, rate: 20, category: '', taxable: null, tax: null });

/** The VAT that follows from the net amount and the rate. */
export const vatOf = (row: VatRow): number => cents(((row.taxable ?? 0) * (row.rate ?? 0)) / 100);

export const totalOf = (rows: VatRow[]): number => cents(rows.reduce((sum, row) => sum + (row.taxable ?? 0) + (row.tax ?? 0), 0));

export const emptyBill = (today: string, supplierId = ''): BillForm => ({
  supplierId, type: 'standard', number: '', issueDate: today, dueDate: '', supplyDate: '', currency: 'EUR',
  iban: '', paymentReference: '', purchaseOrder: '', notes: '', rows: [newRow()]
});

export const billForm = (bill: Bill): BillForm => ({
  supplierId: bill.supplierId, type: bill.type, number: bill.number, issueDate: bill.issueDate.slice(0, 10), dueDate: bill.dueDate?.slice(0, 10) ?? '',
  supplyDate: bill.supplyDate?.slice(0, 10) ?? '', currency: bill.currency, iban: bill.iban, paymentReference: bill.paymentReference,
  purchaseOrder: bill.purchaseOrder, notes: bill.notes,
  rows: (bill.vatBreakdown ?? []).map((vat) => ({ id: nextId++, rate: vat.rate, category: vat.rate ? '' : vat.category, taxable: vat.taxable, tax: vat.tax }))
});

export function toBillInput({ rows, ...form }: BillForm): BillInput {
  return {
    ...form,
    vatBreakdown: rows.map((row) => ({ category: row.rate ? 'S' : row.category, rate: row.rate ?? 0, taxable: row.taxable ?? 0, tax: row.tax ?? 0 }))
  };
}

/** What stops a bill from being saved, or an empty string. */
export function billProblem(form: BillForm): string {
  if (!form.supplierId) return t('Choose a supplier');
  if (!form.number.trim()) return t('Enter the number of the bill');
  if (!form.issueDate) return t('Enter the issue date');
  if (form.rows.some((row) => !row.taxable)) return t('Enter the net amount');
  if (form.rows.some((row) => !row.rate && !row.category)) return t('Choose why there is no VAT');
  return '';
}

/** The month to suggest for the purchase ledger: this one, if VAT of the bill can still be deducted in it. */
export function suggestedPeriod(issueDate: string, today: string): string {
  const issued = issueDate.slice(0, 7);
  const last = `${Number(issued.slice(0, 4)) + 1}${issued.slice(4)}`;
  const current = today.slice(0, 7);
  return current < issued ? issued : current > last ? last : current;
}

export const ledgerColumns: { key: keyof LedgerAmounts; label: string }[] = [
  { key: 'fullBase', label: t('Net, full credit') },
  { key: 'fullVat', label: t('VAT, full credit') },
  { key: 'partialBase', label: t('Net, partial credit') },
  { key: 'partialVat', label: t('VAT, partial credit') },
  { key: 'noCreditBase', label: t('Net, no credit') },
  { key: 'noCreditVat', label: t('VAT, no credit') },
  { key: 'selfAssessedBase', label: t('Net, VAT due by you') }
];

export function ledgerCsv(ledger: VatLedger): string {
  return toCsv([
    [t('Date'), t('Type'), t('Number'), t('Supplier'), t('VAT number'), ...ledgerColumns.map((column) => `${column.label} (${ledger.currency})`)],
    ...ledger.entries.map((entry) => [entry.issueDate.slice(0, 10), entry.type === 'credit_note' ? t('Credit note') : t('Invoice'), entry.number, entry.supplier, entry.vatNumber,
      ...ledgerColumns.map((column) => entry[column.key].toFixed(2))])
  ]);
}
