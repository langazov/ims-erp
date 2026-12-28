// The company's bank accounts and what happened on them
import api, { type Page } from './index';

export interface BankAccount {
  id: string;
  iban: string;
  currency: string;
  balance: number;
  balanceOn: string;
  /** Sum of the transactions that were not imported */
  missing: number;
  lines: number;
  /** Not matched, or only in part */
  openLines: number;
  /** Certain matches of new transactions are booked without asking */
  autoMatch: boolean;
}

export type MatchKind = 'invoice' | 'payment' | 'bill' | 'payout' | 'other';
export type BankCategory = 'fee' | 'tax' | 'salary' | 'transfer' | 'other';

export interface BankMatch {
  id: string;
  kind: MatchKind;
  /** Has the sign of the transaction */
  amount: number;
  targetId: string | null;
  label: string;
  category: BankCategory | '';
  note: string;
  automatic: boolean;
  by: string;
  at: string;
}

export interface BankSuggestion {
  kind: MatchKind;
  targetId: string | null;
  label: string;
  party: string;
  date: string;
  amount: number;
  due: number;
  category: BankCategory | '';
  numberFound: boolean;
  sameAmount: boolean;
  knownIban: boolean;
  certain: boolean;
}

export interface BankLine {
  id: string;
  accountId: string;
  bookedOn: string;
  valueOn: string;
  /** Negative if money left the account */
  amount: number;
  currency: string;
  code: string;
  reference: string;
  /** Of the other party */
  name: string;
  iban: string;
  bic: string;
  text: string;
  matches: BankMatch[];
  /** Has the sign of the amount */
  open: number;
  done: boolean;
}

export interface BankLineFilter {
  accountId?: string;
  direction?: string;
  state?: string;
  search?: string;
  dateFrom?: string;
  dateTo?: string;
  page?: number;
  pageSize?: number;
}

export const getBankAccounts = (): Promise<BankAccount[]> => api.get('/bank/accounts');
export const getBankLines = (filter: BankLineFilter): Promise<Page<BankLine>> => api.get('/bank/lines', { ...filter });
export const setAutoMatch = (id: string, autoMatch: boolean): Promise<unknown> => api.patch(`/bank/accounts/${id}`, { autoMatch });

/** Likely matches, or with a search everything that is found. */
export const getSuggestions = (lineId: string, search = ''): Promise<BankSuggestion[]> => api.get(`/bank/lines/${lineId}/suggestions`, { search });
export const addMatch = (lineId: string, match: { kind: MatchKind; targetId?: string; amount?: number; category?: string; note?: string }): Promise<BankLine> =>
  api.post(`/bank/lines/${lineId}/matches`, match);
export const undoMatch = (lineId: string, matchId: string): Promise<BankLine> => api.delete(`/bank/lines/${lineId}/matches/${matchId}`);

/** Refused with status 409 as long as warnings about the file are not confirmed. */
export function importStatement(file: File, confirm: boolean): Promise<{ added: number; known: number }> {
  const form = new FormData();
  form.append('confirm', String(confirm));
  form.append('file', file);
  return api.post('/bank/import', form);
}
