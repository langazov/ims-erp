import type { InvoiceItem, InvoiceItemInput } from '$lib/shared/api/invoices';

/** A line in the invoice form. Discount and tax are percentages. An emptied number field is null. */
export interface FormLine {
  id: string;
  description: string;
  quantity: number | null;
  unitPrice: number | null;
  discount: number | null;
  taxRate: number | null;
  productId: string | null;
}

export const paymentTermOptions = [
  { value: 'immediate', label: 'Due on Receipt' },
  { value: 'net15', label: 'Net 15' },
  { value: 'net30', label: 'Net 30' },
  { value: 'net45', label: 'Net 45' },
  { value: 'net60', label: 'Net 60' },
  { value: 'custom', label: 'Custom due date' }
];

export const currencyOptions = [
  { value: 'USD', label: 'USD — US Dollar' },
  { value: 'EUR', label: 'EUR — Euro' },
  { value: 'GBP', label: 'GBP — British Pound' }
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

export function newLine(): FormLine {
  return { id: crypto.randomUUID(), description: '', quantity: 1, unitPrice: 0, discount: 0, taxRate: 0, productId: null };
}

const cents = (value: number) => Math.round((value + Number.EPSILON) * 100) / 100;

/** The amounts of one line, rounded per line like the server does. */
export function lineAmounts(line: FormLine) {
  const gross = (line.quantity ?? 0) * (line.unitPrice ?? 0);
  const discount = cents((gross * (line.discount ?? 0)) / 100);
  const net = cents(gross - discount);
  const tax = cents((net * (line.taxRate ?? 0)) / 100);
  return { gross, discount, tax, total: net + tax };
}

export function totals(lines: FormLine[]) {
  const sum = { subtotal: 0, discount: 0, tax: 0, total: 0 };
  for (const line of lines) {
    const amounts = lineAmounts(line);
    sum.subtotal += amounts.gross;
    sum.discount += amounts.discount;
    sum.tax += amounts.tax;
    sum.total += amounts.total;
  }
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
    productId: line.productId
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
      productId: item.productId ?? null
    };
  });
}
