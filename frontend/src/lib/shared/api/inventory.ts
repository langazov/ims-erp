// Inventory API
import api, { type Page, type Params } from './index';
import type { Product } from './products';

export interface InventoryItem {
  id: string;
  tenantId: string;
  productId: string;
  productName: string;
  sku: string;
  warehouseId: string;
  warehouseName: string;
  quantity: number;
  reservedQuantity: number;
  availableQuantity: number;
  locationId: string;
  location: string;
  lowStockThreshold: number;
  unitCost?: number;
  totalValue?: number;
  lastCountDate: string | null;
  status?: string;
  expirationDate?: string | null;
  createdAt: string;
  updatedAt: string;
}

export interface InventoryFilter {
  warehouseId?: string;
  productId?: string;
  /** available, low_stock or out_of_stock */
  status?: string;
  search?: string;
  page?: number;
  pageSize?: number;
  sortBy?: string;
  sortOrder?: 'asc' | 'desc';
}

export interface InventoryListResponse {
  data: InventoryItem[];
  total: number;
  page: number;
  pageSize: number;
  totalPages: number;
}

export interface InventoryStats {
  totalItems: number;
  totalQuantity: number;
  totalValue?: number;
  lowStock: number;
  outOfStock: number;
}

const BASE_PATH = '/inventory/items';

export async function getInventory(filter?: InventoryFilter): Promise<InventoryListResponse> {
  const params = filter as Record<string, string | number | boolean | undefined>;
  return api.get(`${BASE_PATH}`, params);
}

export async function getInventoryById(id: string): Promise<InventoryItem> {
  return api.get(`${BASE_PATH}/${id}`);
}

export async function getInventoryByProduct(productId: string): Promise<InventoryItem[]> {
  return api.get(`${BASE_PATH}/product/${productId}`);
}

export async function adjustInventory(id: string, data: {
  quantity: number;
  reason: string;
  reference?: string;
}): Promise<InventoryItem> {
  return api.post(`${BASE_PATH}/${id}/adjust`, data);
}

export async function createInventoryItem(data: {
  productId: string;
  warehouseId: string;
  locationId?: string;
  quantity: number;
}): Promise<InventoryItem> {
  return api.post(BASE_PATH, data);
}

export async function getInventoryStats(): Promise<InventoryStats> {
  return api.get('/inventory/stats');
}

/** Products whose available stock is at or below their threshold. */
export async function getLowStockProducts(): Promise<Product[]> {
  return api.get(`${BASE_PATH}/low-stock`);
}

export interface StockMovement {
  id: string;
  productId: string;
  productName: string;
  sku: string;
  warehouseId: string;
  warehouseName: string;
  movementType: string;
  quantity: number;
  fromLocation: string;
  toLocation: string;
  reason: string;
  notes: string;
  referenceType: string;
  referenceId: string;
  performedByName: string;
  createdAt: string;
}

export async function getMovements(filter?: Params): Promise<Page<StockMovement>> {
  return api.get('/inventory/transactions', filter);
}

export interface StockAdjustment {
  id: string;
  itemId: string;
  productId: string;
  productName: string;
  sku: string;
  warehouseId: string;
  warehouseName: string;
  currentQuantity: number;
  adjustedQuantity: number;
  difference: number;
  reason: string;
  status: 'pending' | 'approved' | 'rejected';
  requestedBy: string;
  decidedBy: string;
  decidedAt: string | null;
  createdAt: string;
}

export async function getAdjustments(filter?: Params): Promise<Page<StockAdjustment>> {
  return api.get('/inventory/adjustments', filter);
}

export async function createAdjustment(data: { itemId: string; adjustedQuantity: number; reason: string }): Promise<StockAdjustment> {
  return api.post('/inventory/adjustments', data);
}

export async function decideAdjustment(id: string, decision: 'approve' | 'reject'): Promise<StockAdjustment> {
  return api.post(`/inventory/adjustments/${id}/${decision}`);
}

export interface StockReservation {
  id: string;
  itemId: string;
  productId: string;
  productName: string;
  sku: string;
  warehouseId: string;
  warehouseName: string;
  quantity: number;
  status: 'active' | 'fulfilled' | 'released' | 'expired';
  referenceType: string;
  referenceId: string;
  reservedBy: string;
  reservedFor: string;
  expiresAt: string | null;
  createdAt: string;
}

export async function getReservations(filter?: Params): Promise<Page<StockReservation>> {
  return api.get('/inventory/reservations', filter);
}

export async function createReservation(data: {
  itemId: string;
  quantity: number;
  reservedFor: string;
  expiresAt?: string;
}): Promise<StockReservation> {
  return api.post('/inventory/reservations', data);
}

export async function closeReservation(id: string, action: 'release' | 'fulfill'): Promise<StockReservation> {
  return api.post(`/inventory/reservations/${id}/${action}`);
}

export interface CycleCountItem {
  id: string;
  productId: string;
  productName: string;
  sku: string;
  location: string;
  systemQuantity: number;
  countedQuantity: number | null;
  variance: number | null;
  status: 'pending' | 'counted' | 'recount' | 'resolved';
}

export interface CycleCount {
  id: string;
  name: string;
  warehouseId: string;
  warehouseName: string;
  status: 'pending' | 'in_progress' | 'completed' | 'cancelled';
  varianceThreshold: number;
  items: CycleCountItem[];
  totalCounts: number;
  completedCounts: number;
  createdBy: string;
  createdAt: string;
  completedAt: string | null;
}

export async function getCycleCounts(filter?: Params): Promise<Page<CycleCount>> {
  return api.get('/inventory/cycle-counts', filter);
}

export async function createCycleCount(data: { name: string; warehouseId: string; varianceThreshold: number }): Promise<CycleCount> {
  return api.post('/inventory/cycle-counts', data);
}

export async function changeCycleCount(id: string, action: 'start' | 'complete' | 'cancel'): Promise<CycleCount> {
  return api.post(`/inventory/cycle-counts/${id}/${action}`);
}

export async function recordCount(id: string, itemId: string, quantity: number): Promise<CycleCount> {
  return api.post(`/inventory/cycle-counts/${id}/record`, { itemId, quantity });
}
