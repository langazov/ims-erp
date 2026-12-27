// The payment page of an invoice, for clients without an account
import api from './index';

export interface PayPage {
  seller: string;
  invoiceNumber: string;
  currency: string;
  total: number;
  amountDue: number;
  dueDate: string | null;
  state: 'open' | 'processing' | 'paid' | 'closed';
}

const path = (token: string) => `/pay/${encodeURIComponent(token)}`;

export const getPayPage = (token: string): Promise<PayPage> => api.get(path(token));
/** Asks Stripe whether the payment arrived. */
export const refreshPayPage = (token: string): Promise<PayPage> => api.post(`${path(token)}/refresh`);
/** Returns the address where the client pays. */
export const openPayCheckout = (token: string): Promise<{ url: string }> => api.post(`${path(token)}/checkout`);
export const getPayPdf = (token: string): Promise<Blob> => api.download(`${path(token)}/pdf`);
