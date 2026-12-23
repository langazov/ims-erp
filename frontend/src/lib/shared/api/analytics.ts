// Analytics API
import api from './index';

export interface DashboardKPIs {
  revenueToday: number;
  revenueThisMonth: number;
  revenueGrowthPct: number;
  activeOrders: number;
  pendingOrders: number;
  overdueInvoices: number;
  overdueAmount: number;
  lowStockItems: number;
  totalClients: number;
  newClientsThisMonth: number;
}

export interface TimeSeriesPoint {
  date: string;
  value: number;
}

export interface RevenueTimeSeries {
  current: TimeSeriesPoint[];
  previous: TimeSeriesPoint[];
  period: 'daily' | 'weekly' | 'monthly';
}

export interface TopClient {
  clientId: string;
  clientName: string;
  totalRevenue: number;
  invoiceCount: number;
  lastActivity: string;
}

export interface InvoiceAging {
  current: number;
  days1_30: number;
  days31_60: number;
  days61_90: number;
  over90: number;
  totalOutstanding: number;
}

export interface PaymentMethodBreakdown {
  method: string;
  count: number;
  amount: number;
  percentage: number;
}

export interface OrderFulfillmentMetrics {
  totalOrders: number;
  fulfilled: number;
  pending: number;
  cancelled: number;
  fulfillmentRate: number;
  avgFulfillmentDays: number;
}

export type DatePeriod = 'today' | 'week' | 'month' | 'quarter' | 'year' | 'custom';

export async function getDashboardKPIs(period?: DatePeriod): Promise<DashboardKPIs> {
  return api.get('/analytics/dashboard', { period });
}

export async function getRevenueTimeSeries(period: 'daily' | 'weekly' | 'monthly', dateFrom?: string, dateTo?: string): Promise<RevenueTimeSeries> {
  return api.get('/analytics/revenue', { period, dateFrom, dateTo });
}

export interface SalesReport {
  /** The last two weeks */
  orders: { date: string; created: number; delivered: number }[];
  products: { productId: string; name: string; quantity: number; amount: number }[];
  categories: { category: string; amount: number }[];
  /** Products by the state of their stock now */
  stock: { available: number; low: number; out: number };
}

export async function getSales(period?: DatePeriod): Promise<SalesReport> {
  return api.get('/analytics/sales', { period });
}

export async function getTopClients(limit = 10, period?: DatePeriod): Promise<TopClient[]> {
  return api.get('/analytics/top-clients', { limit, period });
}

export async function getInvoiceAging(): Promise<InvoiceAging> {
  return api.get('/analytics/invoice-aging');
}

export async function getPaymentMethodBreakdown(period?: DatePeriod): Promise<PaymentMethodBreakdown[]> {
  return api.get('/analytics/payment-methods', { period });
}

export async function getOrderFulfillmentMetrics(period?: DatePeriod): Promise<OrderFulfillmentMetrics> {
  return api.get('/analytics/order-fulfillment', { period });
}

export async function getInventoryTurnover(warehouseId?: string): Promise<{
  turnoverRate: number;
  avgDaysInStock: number;
  slowMovingItems: number;
}> {
  return api.get('/analytics/inventory-turnover', { warehouseId });
}
