import { t } from '$lib/i18n';
import type { Invoice, InvoiceItem, InvoiceItemInput, InvoiceReferenceInput, VatCategory } from '$lib/shared/api/invoices';

/** A line in the invoice form. Discount and tax are percentages. An emptied number field is null. */
export interface FormLine {
  id: string;
  description: string;
  quantity: number | null;
  unitPrice: number | null;
  discount: number | null;
  taxRate: number | null;
  productId: string | null;
  projectId: string | null;
  unitCode: string;
  vatCategory: VatCategory | '';
  vatReason: string;
}

/** Reasons for a tax rate of 0. */
export const vatCategoryOptions: { value: VatCategory; label: string }[] = [
  { value: 'AE', label: t('Reverse charge') },
  { value: 'K', label: t('Goods to a business in another EU country') },
  { value: 'G', label: t('Export outside the EU') },
  { value: 'E', label: t('Exempt from VAT') },
  { value: 'Z', label: t('Zero rated') },
  { value: 'O', label: t('Not subject to VAT') }
];

export const unitOptions = [
  { value: 'C62', label: t('Pieces') },
  { value: 'HUR', label: t('Hours') },
  { value: 'DAY', label: t('Days') },
  { value: 'MON', label: t('Months') },
  { value: 'KGM', label: t('Kilograms') },
  { value: 'TNE', label: t('Tonnes') },
  { value: 'LTR', label: t('Litres') },
  { value: 'MTR', label: t('Metres') },
  { value: 'KMT', label: t('Kilometres') },
  { value: 'MTK', label: t('Square metres') },
  { value: 'MTQ', label: t('Cubic metres') },
  { value: 'KWH', label: t('Kilowatt hours') }
];

/** Details of an invoice that not every client needs. */
export interface InvoiceReferences {
  supplyDate: string;
  buyerReference: string;
  purchaseOrder: string;
  exchangeRate: number | string;
}

export const noReferences = (): InvoiceReferences => ({ supplyDate: '', buyerReference: '', purchaseOrder: '', exchangeRate: '' });

export const referencesOf = (invoice: Invoice): InvoiceReferences => ({
  supplyDate: invoice.supplyDate?.slice(0, 10) ?? '',
  buyerReference: invoice.buyerReference ?? '',
  purchaseOrder: invoice.purchaseOrder ?? '',
  exchangeRate: invoice.exchangeRate || ''
});

export const toReferenceInput = (value: InvoiceReferences): InvoiceReferenceInput => ({ ...value, exchangeRate: Number(value.exchangeRate) || 0 });

export const paymentTermOptions = [
  { value: 'immediate', label: t('Due on Receipt') },
  { value: 'net15', label: t('Net 15') },
  { value: 'net30', label: t('Net 30') },
  { value: 'net45', label: t('Net 45') },
  { value: 'net60', label: t('Net 60') },
  { value: 'custom', label: t('Custom due date') }
];

export const currencyOptions = [
  { value: 'EUR', label: t('EUR — Euro') },
  { value: 'CZK', label: t('CZK — Czech Koruna') },
  { value: 'DKK', label: t('DKK — Danish Krone') },
  { value: 'HUF', label: t('HUF — Hungarian Forint') },
  { value: 'PLN', label: t('PLN — Polish Zloty') },
  { value: 'RON', label: t('RON — Romanian Leu') },
  { value: 'SEK', label: t('SEK — Swedish Krona') },
  { value: 'CHF', label: t('CHF — Swiss Franc') },
  { value: 'GBP', label: t('GBP — British Pound') },
  { value: 'USD', label: t('USD — US Dollar') }
];

const termDays: Record<string, number> = { immediate: 0, net15: 15, net30: 30, net45: 45, net60: 60 };

/** The due date for a payment term, or undefined for a custom one. Dates are YYYY-MM-DD. */
export function dueDateFor(issueDate: string, term: string): string | undefined {
  if (!issueDate || !(term in termDays)) return undefined;
  const date = new Date(`${issueDate}T00:00:00Z`);
  date.setUTCDate(date.getUTCDate() + termDays[term]);
  return date.toISOString().slice(0, 10);
}

export function termFor(issueDate: string, dueDate: string): string {
  return Object.keys(termDays).find((term) => dueDateFor(issueDate, term) === dueDate) ?? 'custom';
}

export function newLine(projectId: string | null = null): FormLine {
  return { id: crypto.randomUUID(), description: '', quantity: 1, unitPrice: 0, discount: 0, taxRate: 0, productId: null, projectId, unitCode: 'C62', vatCategory: '', vatReason: '' };
}

const cents = (value: number) => Math.round((value + Number.EPSILON) * 100) / 100;

/** The amounts of one line, rounded. The tax of an invoice is not the sum of these, see totals. */
export function lineAmounts(line: FormLine) {
  const gross = (line.quantity ?? 0) * (line.unitPrice ?? 0);
  const discount = cents((gross * (line.discount ?? 0)) / 100);
  const net = cents(gross - discount);
  const tax = cents((net * (line.taxRate ?? 0)) / 100);
  return { gross, discount, tax, total: net + tax };
}

export function totals(lines: FormLine[]) {
  const sum = { subtotal: 0, discount: 0, tax: 0, total: 0 };
  // VAT is rounded once per category and rate, like the server does
  const groups = new Map<string, { rate: number; net: number }>();
  for (const line of lines) {
    const amounts = lineAmounts(line);
    sum.subtotal += amounts.gross;
    sum.discount += amounts.discount;
    const net = amounts.total - amounts.tax;
    sum.total += net;
    const rate = line.taxRate ?? 0;
    const key = `${rate ? 'S' : line.vatCategory} ${rate}`;
    groups.set(key, { rate, net: (groups.get(key)?.net ?? 0) + net });
  }
  for (const { rate, net } of groups.values()) sum.tax += cents((cents(net) * rate) / 100);
  sum.total += sum.tax;
  return sum;
}

export const isFilled = (line: FormLine) => line.description.trim() !== '' && (line.quantity ?? 0) > 0;

/** Lines for the server, which takes the discount as an amount. */
export function toItems(lines: FormLine[]): InvoiceItemInput[] {
  return lines.filter(isFilled).map((line) => ({
    description: line.description.trim(),
    quantity: line.quantity ?? 0,
    unitPrice: line.unitPrice ?? 0,
    discount: lineAmounts(line).discount,
    taxRate: line.taxRate ?? 0,
    productId: line.productId,
    projectId: line.projectId,
    unitCode: line.unitCode,
    vatCategory: line.taxRate ? 'S' : line.vatCategory,
    vatReason: line.taxRate || line.vatCategory !== 'E' ? '' : line.vatReason.trim()
  }));
}

export function fromItems(items: InvoiceItem[]): FormLine[] {
  return items.map((item) => {
    const gross = item.quantity * item.unitPrice;
    return {
      id: crypto.randomUUID(),
      description: item.description,
      quantity: item.quantity,
      unitPrice: item.unitPrice,
      // Not rounded, so that saving again gives exactly the same discount amount
      discount: gross ? Number((((item.discount ?? 0) / gross) * 100).toFixed(6)) : 0,
      taxRate: item.taxRate ?? 0,
      productId: item.productId ?? null,
      projectId: item.projectId ?? null,
      unitCode: item.unitCode || 'C62',
      vatCategory: item.taxRate ? '' : (item.vatCategory ?? ''),
      vatReason: item.vatReason ?? ''
    };
  });
}
