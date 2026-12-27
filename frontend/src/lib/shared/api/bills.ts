import api, { type Page } from './index';
import type { Address } from './clients';
import type { InvoiceParty, VatCategory, VatSubtotal } from './invoices';

export interface Supplier extends InvoiceParty {
  id: string;
  phone: string;
  electronicAddress: string;
  iban: string;
  bic: string;
}

export type SupplierInput = Partial<Omit<Supplier, 'id' | 'address'>> & { address?: Address };

export type BillStatus = 'received' | 'approved' | 'rejected' | 'paid';
export type VatCredit = 'full' | 'partial' | 'none';

export interface Bill {
  id: string;
  supplierId: string;
  type: 'standard' | 'credit_note';
  number: string;
  status: BillStatus;
  /** Typed in, uploaded as an e-invoice, or received from the e-invoice provider */
  source: 'manual' | 'upload' | 'network';
  issueDate: string;
  dueDate: string | null;
  supplyDate: string | null;
  currency: string;
  items: { description: string; quantity: number; unitCode: string; unitPrice: number; total: number; taxRate: number }[] | null;
  vatBreakdown: VatSubtotal[] | null;
  subtotal: number;
  tax: number;
  total: number;
  payable: number;
  seller: InvoiceParty;
  iban: string;
  bic: string;
  paymentReference: string;
  purchaseOrder: string;
  correctsNumber: string;
  notes: string;
  /** The month of the purchase ledger, e.g. "2026-12" */
  vatPeriod: string;
  vatCredit: VatCredit | '';
  exchangeRate: number;
  localCurrency: string;
  approvedBy: string;
  approvedAt: string | null;
  rejectReason: string;
  paidDate: string | null;
  paidNote: string;
  overdue: boolean;
  hasFile: boolean;
  /** What to check before approving. Only set when one bill is loaded. */
  warnings: string[];
  projectId: string | null;
  /** Only set when one bill is loaded */
  projectName: string;
}

export interface BillInput {
  supplierId: string;
  type: Bill['type'];
  number: string;
  issueDate: string;
  dueDate: string;
  supplyDate: string;
  currency: string;
  iban: string;
  paymentReference: string;
  purchaseOrder: string;
  notes: string;
  /** Only for a new bill, see setBillProject */
  projectId?: string;
  vatBreakdown: { category: VatCategory | ''; rate: number; taxable: number; tax: number }[];
}

export interface BillStats {
  received: number;
  approved: number;
  rejected: number;
  paid: number;
  overdue: number;
  /** Approved and not paid, per currency */
  toPay: Record<string, number>;
}

export interface LedgerAmounts {
  fullBase: number;
  fullVat: number;
  partialBase: number;
  partialVat: number;
  noCreditBase: number;
  noCreditVat: number;
  selfAssessedBase: number;
}

export interface VatLedger {
  period: string;
  currency: string;
  entries: (LedgerAmounts & { id: string; number: string; type: Bill['type']; issueDate: string; supplier: string; vatNumber: string })[];
  total: LedgerAmounts;
}

export interface ListFilter {
  search?: string;
  status?: string;
  supplierId?: string;
  projectId?: string;
  page?: number;
  pageSize?: number;
  sortBy?: string;
  sortOrder?: 'asc' | 'desc';
}

export const getSuppliers = (filter: ListFilter = {}): Promise<Page<Supplier>> => api.get('/suppliers', { ...filter });
export const getSupplier = (id: string): Promise<Supplier> => api.get(`/suppliers/${id}`);
export const createSupplier = (data: SupplierInput): Promise<Supplier> => api.post('/suppliers', data);
export const updateSupplier = (id: string, data: SupplierInput): Promise<Supplier> => api.patch(`/suppliers/${id}`, data);
export const deleteSupplier = (id: string): Promise<void> => api.delete(`/suppliers/${id}`);

export const getBills = (filter: ListFilter = {}): Promise<Page<Bill>> => api.get('/bills', { ...filter });
export const getBill = (id: string): Promise<Bill> => api.get(`/bills/${id}`);
export const getBillStats = (): Promise<BillStats> => api.get('/bills/stats');
export const createBill = (data: BillInput): Promise<Bill> => api.post('/bills', data);
export const updateBill = (id: string, data: Partial<BillInput>): Promise<Bill> => api.patch(`/bills/${id}`, data);
export const setBillProject = (id: string, projectId: string | null): Promise<Bill> => api.put(`/bills/${id}/project`, { projectId });
export const deleteBill = (id: string): Promise<void> => api.delete(`/bills/${id}`);
export const getBillXml = (id: string): Promise<Blob> => api.download(`/bills/${id}/xml`);
export const getVatLedger = (period: string): Promise<VatLedger> => api.get('/bills/vat-ledger', { period });

export function importBill(file: File): Promise<Bill> {
  const form = new FormData();
  form.append('file', file);
  return api.post('/bills/import', form);
}

export const approveBill = (id: string, data: { vatPeriod: string; vatCredit: VatCredit; exchangeRate: number; confirm: boolean }): Promise<Bill> => api.post(`/bills/${id}/approve`, data);
export const rejectBill = (id: string, reason: string): Promise<Bill> => api.post(`/bills/${id}/reject`, { reason });
export const payBill = (id: string, data: { paidAt: string; note: string }): Promise<Bill> => api.post(`/bills/${id}/pay`, data);
/** Takes back the last step. */
export const reopenBill = (id: string): Promise<Bill> => api.post(`/bills/${id}/reopen`);
