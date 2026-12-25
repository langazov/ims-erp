// Types
export interface Client {
  id: string;
  tenantId: string;
  code: string;
  name: string;
  email: string;
  phone: string;
  status: ClientStatus;
  vatNumber: string;
  registrationNumber: string;
  /** In the Peppol network, "scheme:number" */
  electronicAddress: string;
  creditLimit: number;
  currentBalance: number;
  billingAddress: Address;
  shippingAddresses: Address[];
  tags: string[];
  orderCount: number;
  invoiceCount: number;
  createdAt: string;
  updatedAt: string;
}

export type ClientStatus = 'active' | 'inactive' | 'suspended' | 'merged';

export interface Address {
  street: string;
  city: string;
  state: string;
  postalCode: string;
  country: string;
}

export interface CreateClientRequest {
  name: string;
  email: string;
  vatNumber?: string;
  registrationNumber?: string;
  electronicAddress?: string;
  phone?: string;
  billingAddress?: Address;
  shippingAddresses?: Address[];
  tags?: string[];
  creditLimit?: number;
  status?: ClientStatus;
}

export interface UpdateClientRequest {
  vatNumber?: string;
  registrationNumber?: string;
  electronicAddress?: string;
  name?: string;
  email?: string;
  phone?: string;
  billingAddress?: Address;
  creditLimit?: number;
  status?: ClientStatus;
  shippingAddresses?: Address[];
  tags?: string[];
}

export interface ClientFilter {
  search?: string;
  status?: ClientStatus;
  tags?: string[];
  page?: number;
  pageSize?: number;
  sortBy?: string;
  sortOrder?: 'asc' | 'desc';
}

export interface ClientListResponse {
  data: Client[];
  total: number;
  page: number;
  pageSize: number;
  totalPages: number;
}

// API Functions
import api from './index';

const BASE_PATH = '/clients';

export async function getClients(filter?: ClientFilter): Promise<ClientListResponse> {
  const params = filter as Record<string, string | number | boolean | undefined>;
  return api.get(`${BASE_PATH}`, params);
}

export async function getClientById(id: string): Promise<Client> {
  return api.get(`${BASE_PATH}/${id}`);
}

export async function createClient(data: CreateClientRequest): Promise<Client> {
  return api.post(`${BASE_PATH}`, data);
}

export async function updateClient(id: string, data: UpdateClientRequest): Promise<Client> {
  return api.patch(`${BASE_PATH}/${id}`, data);
}

export async function deleteClient(id: string): Promise<void> {
  return api.delete(`${BASE_PATH}/${id}`);
}

export async function getClientCreditStatus(id: string): Promise<{
  availableCredit: number;
  utilization: number;
  status: string;
}> {
  return api.get(`${BASE_PATH}/${id}/credit-status`);
}

export async function assignCreditLimit(
  id: string,
  limit: number,
  reason = ''
): Promise<Client> {
  return api.post(`${BASE_PATH}/${id}/credit-limit`, { limit, reason });
}

export interface CreditEntry {
  id: string;
  date: string;
  type: string;
  description: string;
  amount: number;
  balance: number;
}

export async function getCreditHistory(id: string): Promise<CreditEntry[]> {
  return api.get(`${BASE_PATH}/${id}/credit-history`);
}

export async function setClientStatuses(ids: string[], status: ClientStatus): Promise<{ updated: number }> {
  return api.post(`${BASE_PATH}/bulk-status`, { ids, status });
}

export interface ImportResult {
  created: number;
  errors: { row: number; message: string }[];
}

export async function importClients(clients: CreateClientRequest[]): Promise<ImportResult> {
  return api.post(`${BASE_PATH}/import`, { clients });
}

/** Moves the orders, invoices and payments of the sources to the target. */
export async function mergeClients(targetId: string, sourceIds: string[]): Promise<Client> {
  return api.post(`${BASE_PATH}/merge`, { targetId, sourceIds });
}
