// Orders API
import api from './index';
import type { Invoice } from './invoices';

export interface Order {
  id: string;
  tenantId: string;
  orderNumber: string;
  clientId: string;
  clientName: string;
  status: OrderStatus;
  items: OrderItem[];
  subtotal: number;
  tax: number;
  total: number;
  currency: string;
  shippingAddress: Address | null;
  trackingNumber: string;
  carrier: string;
  invoiceId: string | null;
  projectId: string | null;
  projectName: string;
  notes: string;
  createdAt: string;
  updatedAt: string;
}

export type OrderStatus = 'pending' | 'confirmed' | 'processing' | 'shipped' | 'delivered' | 'cancelled';

export interface OrderItem {
  productId: string;
  productName: string;
  quantity: number;
  unitPrice: number;
  total: number;
}

export interface Address {
  street: string;
  city: string;
  state: string;
  postalCode: string;
  country: string;
}

export interface OrderFilter {
  status?: OrderStatus;
  clientId?: string;
  projectId?: string;
  search?: string;
  page?: number;
  pageSize?: number;
  sortBy?: string;
  sortOrder?: 'asc' | 'desc';
}

export interface OrderListResponse {
  data: Order[];
  total: number;
  page: number;
  pageSize: number;
  totalPages: number;
}

const BASE_PATH = '/orders';

export async function getOrders(filter?: OrderFilter): Promise<OrderListResponse> {
  const params = filter as Record<string, string | number | boolean | undefined>;
  return api.get(`${BASE_PATH}`, params);
}

export async function getOrderById(id: string): Promise<Order> {
  return api.get(`${BASE_PATH}/${id}`);
}

export async function createOrder(data: {
  clientId: string;
  /** Free-text lines have no productId. A product without a unitPrice gets its current price */
  items: { productId?: string; productName?: string; quantity: number; unitPrice?: number }[];
  shippingAddress?: Address;
  /** Percent */
  taxRate?: number;
  projectId?: string;
  notes?: string;
}): Promise<Order> {
  return api.post(`${BASE_PATH}`, data);
}

export async function updateOrderStatus(id: string, status: OrderStatus, trackingNumber?: string): Promise<Order> {
  return api.patch(`${BASE_PATH}/${id}`, { status, trackingNumber: trackingNumber || undefined });
}

/** Also moves the invoice of the order. */
export async function setOrderProject(id: string, projectId: string | null): Promise<Order> {
  return api.put(`${BASE_PATH}/${id}/project`, { projectId });
}

/** Creates a draft invoice with the lines of an order. */
export async function invoiceOrder(id: string): Promise<Invoice> {
  return api.post(`${BASE_PATH}/${id}/invoice`);
}

export async function deleteOrder(id: string): Promise<void> {
  return api.delete(`${BASE_PATH}/${id}`);
}

export async function getOrderStats(): Promise<{
  pending: number;
  processing: number;
  shipped: number;
  delivered: number;
  total: number;
}> {
  return api.get('/orders/report/summary');
}
