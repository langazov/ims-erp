// What is going on at Stripe: its state, disputes, payouts and fees
import api, { type Page } from './index';

export interface StripeStatus {
  connected: boolean;
  /** Real money, not Stripe's test mode */
  live: boolean;
  /** The secret that proves messages come from Stripe is set */
  webhook: boolean;
  lastEventAt: string | null;
  lastSyncAt: string | null;
  lastSyncError: string;
  waitingEvents: number;
  failedEvents: number;
  openDisputes: number;
}

export interface StripeEvent {
  id: string;
  type: string;
  objectId: string;
  status: 'queued' | 'done' | 'failed';
  attempts: number;
  error: string;
  createdAt: string;
}

export interface Dispute {
  id: string;
  paymentId: string;
  paymentNumber: string;
  invoiceId: string;
  invoiceNumber: string;
  clientName: string;
  amount: number;
  currency: string;
  fee: number;
  feeCurrency: string;
  reason: string;
  /** As Stripe names it, e.g. needs_response */
  status: string;
  needsReply: boolean;
  replyBy: string | null;
  stripeUrl: string;
  createdAt: string;
}

export interface Payout {
  id: string;
  stripeId: string;
  amount: number;
  currency: string;
  status: string;
  /** Stripe can only tell what an automatic payout consists of */
  automatic: boolean;
  problem: string;
  arrivesAt: string;
  /** The amounts below are known */
  itemized: boolean;
  payments: number;
  refunds: number;
  disputes: number;
  fees: number;
  other: number;
  difference: number;
  createdAt: string;
}

export interface PayoutLine {
  id: string;
  kind: 'payment' | 'refund' | 'dispute' | 'fee' | 'other';
  description: string;
  paymentId: string | null;
  paymentNumber: string;
  amount: number;
  fee: number;
  net: number;
  currency: string;
  createdAt: string;
}

export interface MonthlyFee {
  month: string;
  currency: string;
  total: number;
}

const BASE = '/payments/stripe';

export const getStripeStatus = (): Promise<StripeStatus> => api.get(`${BASE}/status`);
export const getFailedStripeEvents = (): Promise<Page<StripeEvent>> => api.get(`${BASE}/events`, { status: 'failed' });
export const retryStripeEvent = (id: string): Promise<StripeEvent> => api.post(`${BASE}/events/${id}/retry`);
/** Compares open payments and everything recent with Stripe now. This also happens every hour. */
export const syncStripe = (): Promise<StripeStatus> => api.post(`${BASE}/sync`);
export const getDisputes = (params: { open?: boolean; page?: number; pageSize?: number }): Promise<Page<Dispute>> => api.get(`${BASE}/disputes`, params);
export const getPayouts = (params: { page?: number; pageSize?: number }): Promise<Page<Payout>> => api.get(`${BASE}/payouts`, params);
export const getPayout = (id: string): Promise<Payout & { lines: PayoutLine[] }> => api.get(`${BASE}/payouts/${id}`);
export const getStripeFees = (): Promise<MonthlyFee[]> => api.get(`${BASE}/fees`);
