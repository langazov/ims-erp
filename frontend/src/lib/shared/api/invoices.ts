// Invoices API
import api from './index';
import type { Address } from './clients';

export interface Invoice {
  id: string;
  tenantId: string;
  invoiceNumber: string;
  clientId: string;
  clientName: string;
  /** Of the items */
  projects: { id: string; name: string }[];
  status: InvoiceStatus;
  items: InvoiceItem[];
  subtotal: number;
  tax: number;
  discount: number;
  total: number;
  amountPaid: number;
  amountDue: number;
  currency: string;
  issueDate: string;
  dueDate: string;
  paidDate: string | null;
  notes: string;
  terms: string;
  type: 'standard' | 'credit_note';
  supplyDate: string | null;
  buyerReference: string;
  purchaseOrder: string;
  /** Units of taxCurrency for one unit of currency */
  exchangeRate: number;
  taxCurrency: string;
  taxTotalLocal: number;
  vatBreakdown: VatSubtotal[] | null;
  /** Copied when the invoice is sent */
  seller: InvoiceParty | null;
  buyer: InvoiceParty | null;
  creditedTotal: number;
  /** The invoice that a credit note is for */
  correctsId: string | null;
  correctsNumber: string;
  creditReason: string;
  /** Sending through the e-invoice provider, null if it is not used */
  delivery: { status: 'queued' | 'sent' | 'failed'; providerId: string; error: string; sentAt: string | null } | null;
  /** The public payment page, empty if there is none */
  payUrl: string;
  /** A payment page can be made */
  canPayOnline: boolean;
  createdAt: string;
  updatedAt: string;
}

/** EN 16931 codes: standard, zero rated, exempt, reverse charge, intra-Community, export, out of scope. */
export type VatCategory = 'S' | 'Z' | 'E' | 'AE' | 'K' | 'G' | 'O';

export interface VatSubtotal {
  category: VatCategory | '';
  rate: number;
  taxable: number;
  tax: number;
  reason: string;
}

export interface InvoiceParty {
  name: string;
  vatNumber: string;
  registrationNumber: string;
  address: Address;
  email: string;
}

/** The seller on all invoices. */
export interface Company extends InvoiceParty {
  phone: string;
  iban: string;
  bic: string;
  electronicAddress: string;
  numbering: 'yearly' | 'continuous';
  /** In which its country states VAT */
  currency: string;
  /** Whether an e-invoice provider is set up */
  provider: boolean;
  /** Whether Stripe is connected */
  onlinePayments: boolean;
  /** New invoices get no payment page */
  paymentLinksOff: boolean;
}

export type InvoiceStatus = 'draft' | 'sent' | 'paid' | 'overdue' | 'cancelled' | 'refunded' | 'credited' | 'issued';

export interface InvoiceItem {
  id: string;
  description: string;
  quantity: number;
  unitPrice: number;
  /** An amount, taken off the line before tax */
  discount?: number;
  /** Percent */
  taxRate?: number;
  productId?: string | null;
  /** UN/ECE Recommendation 20, e.g. C62 for pieces */
  unitCode: string;
  /** Needed when the tax rate is 0 */
  vatCategory: VatCategory | '';
  vatReason: string;
  creditedQuantity: number;
  projectId?: string | null;
  total: number;
}

/** A line as sent to the server, which works out the totals. */
export type InvoiceItemInput = Omit<InvoiceItem, 'id' | 'total' | 'creditedQuantity'>;

export interface InvoiceFilter {
  status?: InvoiceStatus;
  clientId?: string;
  projectId?: string;
  type?: string;
  correctsId?: string;
  search?: string;
  page?: number;
  pageSize?: number;
  sortBy?: string;
  sortOrder?: 'asc' | 'desc';
}

export interface InvoiceListResponse {
  data: Invoice[];
  total: number;
  page: number;
  pageSize: number;
  totalPages: number;
}

const BASE_PATH = '/invoices';

export async function getInvoices(filter?: InvoiceFilter): Promise<InvoiceListResponse> {
  const params = filter as Record<string, string | number | boolean | undefined>;
  return api.get(`${BASE_PATH}`, params);
}

export async function getInvoiceById(id: string): Promise<Invoice> {
  return api.get(`${BASE_PATH}/${id}`);
}

/** Puts all items on a project, also after the invoice was sent. */
export async function setInvoiceProject(id: string, projectId: string | null): Promise<Invoice> {
  return api.put(`${BASE_PATH}/${id}/project`, { projectId });
}

export interface InvoiceReferenceInput {
  supplyDate: string;
  buyerReference: string;
  purchaseOrder: string;
  exchangeRate: number;
}

export async function createInvoice(data: {
  clientId: string;
  items: InvoiceItemInput[];
  currency?: string;
  issueDate?: string;
  dueDate?: string;
  notes?: string;
  terms?: string;
} & Partial<InvoiceReferenceInput>): Promise<Invoice> {
  return api.post(`${BASE_PATH}`, data);
}

export async function updateInvoice(id: string, data: Partial<{
  clientId: string;
  items: InvoiceItemInput[];
  currency: string;
  issueDate: string;
  dueDate: string;
  notes: string;
  terms: string;
  status: InvoiceStatus;
} & InvoiceReferenceInput>): Promise<Invoice> {
  return api.patch(`${BASE_PATH}/${id}`, data);
}

export async function deleteInvoice(id: string): Promise<void> {
  return api.delete(`${BASE_PATH}/${id}`);
}

export async function markInvoiceAsPaid(id: string): Promise<Invoice> {
  return api.post(`${BASE_PATH}/${id}/pay`, {});
}

export async function getInvoicePdf(id: string): Promise<Blob> {
  return api.download(`${BASE_PATH}/${id}/pdf`);
}

/** The e-invoice, UBL that follows EN 16931. */
export async function getInvoiceXml(id: string): Promise<Blob> {
  return api.download(`${BASE_PATH}/${id}/xml`);
}

export async function createCreditNote(id: string, data: { reason: string; items?: { lineId: string; quantity: number }[] }): Promise<Invoice> {
  return api.post(`${BASE_PATH}/${id}/credit-note`, data);
}

export async function createPayLink(id: string): Promise<Invoice> {
  return api.post(`${BASE_PATH}/${id}/pay-link`);
}

/** The old address stops working for good. */
export async function deletePayLink(id: string): Promise<Invoice> {
  return api.delete(`${BASE_PATH}/${id}/pay-link`);
}

export async function emailInvoice(id: string, data: { to: string; message: string }): Promise<void> {
  return api.post(`${BASE_PATH}/${id}/email`, data);
}

/** Sends the e-invoice through the provider, again if it failed. */
export async function deliverInvoice(id: string): Promise<Invoice> {
  return api.post(`${BASE_PATH}/${id}/deliver`);
}

export async function getCreditNotes(id: string): Promise<Invoice[]> {
  return (await getInvoices({ type: 'credit_note', correctsId: id, pageSize: 100 })).data;
}

export async function getCompany(): Promise<Company> {
  return api.get(`${BASE_PATH}/company`);
}

export async function updateCompany(company: Company): Promise<Company> {
  const { currency, provider, ...data } = company;
  return api.put(`${BASE_PATH}/company`, data);
}

export async function getInvoiceStats(): Promise<{
  total: number;
  draft: number;
  sent: number;
  paid: number;
  overdue: number;
  totalAmount: number;
  paidAmount: number;
}> {
  return api.get(`${BASE_PATH}/stats`);
}
