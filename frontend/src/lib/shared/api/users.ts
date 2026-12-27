// Users API
import api from './index';

export interface User {
  id: string;
  tenantId: string;
  email: string;
  name: string;
  role: UserRole;
  status: UserStatus;
  avatar: string | null;
  lastLogin: string | null;
  /** Set if the user signs in with IMS Authy, or someone there has the same email and asks to be linked */
  authy?: { linked: boolean; groups: string[]; url?: string; request?: { subject: string; name: string; at: string } };
  createdAt: string;
  updatedAt: string;
}

/** A built-in role (admin, manager, user, viewer) or the name of one you made. */
export type UserRole = string;
export type UserStatus = 'active' | 'inactive' | 'suspended' | 'pending' | 'locked';

export interface UserFilter {
  role?: UserRole;
  status?: UserStatus;
  search?: string;
  page?: number;
  pageSize?: number;
  sortBy?: string;
  sortOrder?: 'asc' | 'desc';
}

export interface UserListResponse {
  data: User[];
  total: number;
  page: number;
  pageSize: number;
  totalPages: number;
}

const BASE_PATH = '/users';

export async function getUsers(filter?: UserFilter): Promise<UserListResponse> {
  return api.get(`${BASE_PATH}`, filter as Record<string, string | number | boolean | undefined>);
}

export async function getUserById(id: string): Promise<User> {
  return api.get(`${BASE_PATH}/${id}`);
}

export async function createUser(data: {
  email: string;
  name: string;
  role: UserRole;
  /** Without a password the user chooses one through the returned link */
  password?: string;
}): Promise<User & { inviteUrl?: string }> {
  return api.post(`${BASE_PATH}`, data);
}

export async function updateUser(id: string, data: Partial<{
  name: string;
  role: UserRole;
  status: UserStatus;
}>): Promise<User> {
  return api.patch(`${BASE_PATH}/${id}`, data);
}

export async function deleteUser(id: string): Promise<void> {
  return api.delete(`${BASE_PATH}/${id}`);
}

export async function linkAuthy(id: string, subject: string): Promise<User> {
  return api.post(`${BASE_PATH}/${id}/authy`, { subject });
}

export async function unlinkAuthy(id: string): Promise<User> {
  return api.delete(`${BASE_PATH}/${id}/authy`);
}

/** A user who has not signed in with IMS Authy yet, with the group that is closest to their role. */
export type AuthyReportLine = User & { group: string; missing: string[]; extra: string[] };

export async function getAuthyReport(): Promise<{ users: AuthyReportLine[] }> {
  return api.get(`${BASE_PATH}/authy-report`);
}

export async function getUserStats(): Promise<{
  total: number;
  active: number;
  inactive: number;
  admin: number;
}> {
  return api.get(`${BASE_PATH}/stats`);
}

export interface Role {
  /** The name, for a built-in role */
  id: string;
  name: string;
  description: string;
  permissions: string[];
  userCount: number;
  isSystem: boolean;
}

export async function getRoles(): Promise<Role[]> {
  return api.get('/roles');
}

export async function getPermissionList(): Promise<{ modules: { name: string; actions: string[] }[] }> {
  return api.get('/roles/permissions');
}

export async function createRole(data: Pick<Role, 'name' | 'description' | 'permissions'>): Promise<Role> {
  return api.post('/roles', data);
}

export async function updateRole(id: string, data: Partial<Pick<Role, 'name' | 'description' | 'permissions'>>): Promise<Role> {
  return api.patch(`/roles/${id}`, data);
}

export async function deleteRole(id: string): Promise<void> {
  return api.delete(`/roles/${id}`);
}
