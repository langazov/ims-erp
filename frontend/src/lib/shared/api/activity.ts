// Activity, search and notifications
import api, { type Page, type Params } from './index';

export interface Activity {
  id: string;
  module: string;
  action: string;
  entityId: string;
  entityName: string;
  detail: string;
  userEmail: string;
  createdAt: string;
}

export async function getActivity(filter?: Params): Promise<Page<Activity>> {
  return api.get('/activity', filter);
}

export interface SearchResult {
  id: string;
  type: 'client' | 'product' | 'order' | 'invoice' | 'document' | 'user';
  title: string;
  subtitle: string;
  url: string;
}

export async function searchEverything(query: string): Promise<SearchResult[]> {
  return api.get('/search', { q: query });
}

export interface Notification {
  id: string;
  type: 'info' | 'warning' | 'error';
  title: string;
  message: string;
  url: string;
  timestamp: string;
  read: boolean;
}

export async function getNotifications(): Promise<Notification[]> {
  return api.get('/notifications');
}

/** Marks notifications as read, or all of them without ids. */
export async function markNotificationsRead(ids: string[] = []): Promise<void> {
  await api.post('/notifications/read', { ids });
}
