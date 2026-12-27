// Products API
import api from './index';

export interface Product {
  id: string;
  tenantId: string;
  sku: string;
  name: string;
  description: string;
  category: string;
  price: number;
  cost?: number;
  /** Only while a sale is running */
  salePrice: number | null;
  stockQuantity: number;
  availableQuantity: number;
  lowStockThreshold: number;
  trackStock: boolean;
  attributes: Record<string, string>;
  variantOf: string | null;
  unit: string;
  images: string[];
  status: ProductStatus;
  createdAt: string;
  updatedAt: string;
}

export type ProductStatus = 'active' | 'inactive' | 'discontinued';

export interface ProductFilter {
  category?: string;
  status?: ProductStatus;
  includeVariants?: boolean;
  search?: string;
  page?: number;
  pageSize?: number;
  sortBy?: string;
  sortOrder?: 'asc' | 'desc';
}

export interface ProductListResponse {
  data: Product[];
  total: number;
  page: number;
  pageSize: number;
  totalPages: number;
}

const BASE_PATH = '/products';

export async function getProducts(filter?: ProductFilter): Promise<ProductListResponse> {
  const params = filter as Record<string, string | number | boolean | undefined>;
  return api.get(`${BASE_PATH}`, params);
}

export async function getProductById(id: string): Promise<Product> {
  return api.get(`${BASE_PATH}/${id}`);
}

export async function createProduct(data: {
  sku: string;
  name: string;
  attributes?: Record<string, string>;
  description?: string;
  category?: string;
  price: number;
  cost?: number;
  stockQuantity?: number;
  lowStockThreshold?: number;
  unit?: string;
}): Promise<Product> {
  return api.post(`${BASE_PATH}`, data);
}

export async function updateProduct(id: string, data: Partial<{
  sku: string;
  attributes: Record<string, string>;
  name: string;
  description: string;
  category: string;
  price: number;
  cost?: number;
  stockQuantity: number;
  lowStockThreshold: number;
  unit: string;
  status: ProductStatus;
}>): Promise<Product> {
  return api.patch(`${BASE_PATH}/${id}`, data);
}

export async function deleteProduct(id: string): Promise<void> {
  return api.delete(`${BASE_PATH}/${id}`);
}

export async function getProductStats(): Promise<{
  total: number;
  active: number;
  lowStock: number;
  outOfStock: number;
}> {
  return api.get(`${BASE_PATH}/stats`);
}

export interface Category {
  id: string;
  name: string;
  slug: string;
  description: string;
  parentId: string | null;
  status: string;
  sortOrder: number;
  productCount: number;
  createdAt: string;
  updatedAt: string;
}

export type CategoryInput = Partial<Pick<Category, 'name' | 'slug' | 'description' | 'parentId' | 'status' | 'sortOrder'>>;

export async function getCategories(): Promise<Category[]> {
  return api.get(`${BASE_PATH}/categories`);
}

export async function createCategory(data: CategoryInput): Promise<Category> {
  return api.post(`${BASE_PATH}/categories`, data);
}

export async function updateCategory(id: string, data: CategoryInput): Promise<Category> {
  return api.patch(`${BASE_PATH}/categories/${id}`, data);
}

export async function deleteCategory(id: string): Promise<void> {
  return api.delete(`${BASE_PATH}/categories/${id}`);
}

export async function getVariants(productId: string): Promise<Product[]> {
  return api.get(`${BASE_PATH}/${productId}/variants`);
}

export async function createVariant(productId: string, data: {
  sku: string;
  name: string;
  price?: number;
  cost?: number;
  stockQuantity?: number;
  attributes: Record<string, string>;
  status?: ProductStatus;
}): Promise<Product> {
  return api.post(`${BASE_PATH}/${productId}/variants`, data);
}

export interface PriceTier {
  id: string;
  name: string;
  minQuantity: number;
  price: number;
  discount: number;
}

export interface PriceChange {
  id: string;
  type: 'base' | 'sale';
  price: number;
  oldPrice: number;
  startDate: string | null;
  endDate: string | null;
  createdBy: string;
  createdAt: string;
}

export interface Pricing {
  product: Product;
  tiers: PriceTier[];
  history: PriceChange[];
}

export async function getPricing(productId: string): Promise<Pricing> {
  return api.get(`${BASE_PATH}/${productId}/pricing`);
}

export async function changePrice(productId: string, data: {
  type: 'base' | 'sale';
  price?: number;
  cost?: number;
  startDate?: string;
  endDate?: string;
}): Promise<Pricing> {
  return api.post(`${BASE_PATH}/${productId}/pricing`, data);
}

export async function saveTier(productId: string, data: { id?: string; name: string; minQuantity: number; price: number }): Promise<Pricing> {
  const { id, ...tier } = data;
  const path = `${BASE_PATH}/${productId}/pricing/tiers`;
  return id ? api.patch(`${path}/${id}`, tier) : api.post(path, tier);
}

export async function deleteTier(productId: string, tierId: string): Promise<Pricing> {
  return api.delete(`${BASE_PATH}/${productId}/pricing/tiers/${tierId}`);
}
