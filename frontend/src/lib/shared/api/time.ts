import api, { type Page } from './index';
import type { Invoice } from './invoices';

/** Rates and amounts are only sent to those who manage time. */
export interface Position {
  id: string;
  name: string;
  rate?: number;
}

export interface Person {
  id: string;
  name: string;
}

export interface Member {
  userId: string;
  userName: string;
  positionId: string;
  positionName: string;
  rate?: number;
}

export interface Project {
  id: string;
  name: string;
  clientId: string;
  clientName: string;
  description: string;
  status: 'active' | 'archived';
  currency: string;
  purchaseOrder: string;
  /** Fixed: an agreed price, usually an order. Its time is not invoiced. */
  billing: 'hourly' | 'fixed';
  /** A person can be listed several times, once for each position */
  members: Member[];
}

export type ProjectInput = Partial<Omit<Project, 'id' | 'clientName' | 'members'>> & { members?: { userId: string; positionId: string; rate: number }[] };

export type TimeStatus = 'draft' | 'submitted' | 'approved' | 'rejected';

export interface TimeEntry {
  id: string;
  projectId: string;
  projectName: string;
  userId: string;
  userName: string;
  positionId: string;
  positionName: string;
  /** e.g. "2026-12-31" */
  date: string;
  minutes: number;
  description: string;
  billable: boolean;
  status: TimeStatus;
  rejectReason: string;
  invoiced: boolean;
  invoiceId?: string;
  invoiceNumber?: string;
  rate?: number;
  currency?: string;
}

export interface TimeEntryInput {
  projectId: string;
  positionId: string;
  date: string;
  minutes: number;
  description: string;
  billable: boolean;
}

export interface TimeFilter {
  projectId?: string;
  userId?: string;
  status?: string;
  dateFrom?: string;
  dateTo?: string;
  page?: number;
  pageSize?: number;
}

export interface Timer {
  projectId: string;
  positionId: string;
  description: string;
  billable: boolean;
  startedAt: string;
  /** Since the start */
  seconds: number;
}

export interface UnbilledProject {
  id: string;
  name: string;
  clientId: string;
  clientName: string;
  currency: string;
  minutes: number;
  pendingMinutes: number;
  value: number;
}

export interface Unbilled {
  projects: UnbilledProject[];
  /** Credited invoices whose time can be billed again. The number is empty if the invoice does not exist. */
  releasable: { id: string; number: string; minutes: number }[];
}

export type Grouping = 'position' | 'person' | 'entry';

export interface TimeInvoiceInput {
  projectIds: string[];
  dateFrom: string;
  dateTo: string;
  groupBy: Grouping;
  taxRate: number;
}

export interface TimeInvoicePreview {
  currency: string;
  lines: { description: string; hours: number; rate: number; total: number }[];
  subtotal: number;
  tax: number;
  total: number;
  pendingMinutes: number;
}

export interface TimeTotals {
  minutes: number;
  billableMinutes: number;
  approvedMinutes: number;
  invoicedMinutes: number;
  /** Approved billable time, per currency */
  value?: Record<string, number>;
  invoiced?: Record<string, number>;
}

export interface TimeGroup extends TimeTotals {
  id: string;
  name: string;
}

export interface DeveloperReport extends TimeGroup {
  /** Days on which time was entered */
  days: number;
  projects: TimeGroup[];
  positions: TimeGroup[];
}

export interface TimeReport {
  total: TimeTotals;
  developers: DeveloperReport[];
  projects: TimeGroup[];
  positions: TimeGroup[];
  days: { date: string; minutes: number; billableMinutes: number }[];
}

/** An order, invoice or bill of a project. Amounts are without VAT, those of credit notes are negative. */
export interface ProjectRecord {
  id: string;
  number: string;
  type?: string;
  /** Of the supplier */
  name?: string;
  status: string;
  date: string;
  currency: string;
  amount: number;
}

/** Amounts are per currency. Lists are null without permission to see them. */
export interface ProjectSummary {
  time: TimeTotals;
  orders: ProjectRecord[] | null;
  invoices: ProjectRecord[] | null;
  bills: ProjectRecord[] | null;
  ordered: Record<string, number>;
  invoiced: Record<string, number>;
  drafts: Record<string, number>;
  /** Approved time that is not on an invoice */
  unbilled: Record<string, number>;
  costs: Record<string, number>;
  /** Invoiced less approved bills */
  balance: Record<string, number> | null;
}

export const getPeople = (): Promise<Person[]> => api.get('/time/people');
export const getPositions = (): Promise<Position[]> => api.get('/time/positions');
export const createPosition = (data: { name: string; rate: number }): Promise<Position> => api.post('/time/positions', data);
export const updatePosition = (id: string, data: { name: string; rate: number }): Promise<Position> => api.patch(`/time/positions/${id}`, data);
export const deletePosition = (id: string): Promise<void> => api.delete(`/time/positions/${id}`);

export const getProjects = (filter: { search?: string; status?: string; clientId?: string; page?: number; pageSize?: number; sortBy?: string; sortOrder?: 'asc' | 'desc' } = {}): Promise<Page<Project>> =>
  api.get('/time/projects', { ...filter });
export const getProject = (id: string): Promise<Project> => api.get(`/time/projects/${id}`);
export const getProjectSummary = (id: string): Promise<ProjectSummary> => api.get(`/time/projects/${id}/summary`);
export const createProject = (data: ProjectInput): Promise<Project> => api.post('/time/projects', data);
export const updateProject = (id: string, data: ProjectInput): Promise<Project> => api.patch(`/time/projects/${id}`, data);
export const deleteProject = (id: string): Promise<void> => api.delete(`/time/projects/${id}`);

export const getTimeEntries = (filter: TimeFilter = {}): Promise<Page<TimeEntry>> => api.get('/time/entries', { ...filter });
export const createTimeEntry = (data: TimeEntryInput): Promise<TimeEntry> => api.post('/time/entries', data);
export const updateTimeEntry = (id: string, data: TimeEntryInput): Promise<TimeEntry> => api.patch(`/time/entries/${id}`, data);
export const deleteTimeEntry = (id: string): Promise<void> => api.delete(`/time/entries/${id}`);
export const changeTimeStatus = (ids: string[], action: 'submit' | 'withdraw' | 'approve' | 'reject' | 'reopen', reason = ''): Promise<{ changed: number }> =>
  api.post('/time/entries/status', { ids, action, reason });

export const getTimer = (): Promise<Timer | undefined> => api.get('/time/timer');
export const startTimer = (data: Pick<TimeEntryInput, 'projectId' | 'positionId' | 'description' | 'billable'>): Promise<Timer> => api.post('/time/timer', data);
export const stopTimer = (date: string, description: string): Promise<TimeEntry> => api.post('/time/timer/stop', { date, description });
export const discardTimer = (): Promise<void> => api.delete('/time/timer');

export const getUnbilled = (dateFrom: string, dateTo: string): Promise<Unbilled> => api.get('/time/unbilled', { dateFrom, dateTo });
export const previewTimeInvoice = (data: TimeInvoiceInput): Promise<TimeInvoicePreview> => api.post('/time/invoices/preview', data);
export const createTimeInvoice = (data: TimeInvoiceInput): Promise<Invoice> => api.post('/time/invoices', data);
export const releaseTimeInvoice = (id: string): Promise<void> => api.post(`/time/invoices/${id}/release`);

export const getTimeReport = (filter: Pick<TimeFilter, 'projectId' | 'userId' | 'dateFrom' | 'dateTo'>): Promise<TimeReport> => api.get('/time/report', { ...filter });
