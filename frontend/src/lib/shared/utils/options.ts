import { get } from 'svelte/store';
import { can } from '../stores/permissions';
import { getClients } from '../api/clients';
import { getWarehouses } from '../api/warehouse';
import { loadAll } from './files';

export interface Option {
  value: string;
  label: string;
}

/** Warehouses for a select box. With `all`, the first option means no choice. A failure gives an empty list, and so does not being allowed to see them. */
export async function warehouseOptions(all?: string): Promise<Option[]> {
  const warehouses = !get(can)('warehouse:read') ? [] : await loadAll((page, pageSize) => getWarehouses({ page, pageSize })).catch(() => []);
  const options = warehouses.map((warehouse) => ({ value: warehouse.id, label: warehouse.name }));
  return all === undefined ? options : [{ value: '', label: all }, ...options];
}

/** Clients that new documents can be made for. */
export async function clientOptions(): Promise<Option[]> {
  const clients = await loadAll((page, pageSize) => getClients({ page, pageSize, status: 'active', sortBy: 'name', sortOrder: 'asc' }));
  return clients.map((client) => ({ value: client.id, label: client.name }));
}
