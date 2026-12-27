import { derived } from 'svelte/store';
import { label, locale, plural, t } from '$lib/i18n';
import { can, may } from '$lib/shared/stores/permissions';
import type { Project, TimeEntry, TimeReport, TimeTotals } from '$lib/shared/api/time';
import { toCsv } from '$lib/shared/utils/files';

export const canSeeProjects = may('time:read');
export const canTrack = may('time:write');
/** Projects, positions, rates and invoices */
export const canManage = may('time:manage');
export const canApprove = may('time:approve');
/** Everyone's time, instead of only their own */
export const seesEveryone = derived(can, (check) => check('time:manage') || check('time:approve'));

export const money = (amount: number, currency: string): string => new Intl.NumberFormat(locale, { style: 'currency', currency }).format(amount);

/** Amounts in several currencies, e.g. "€100.00 + $50.00" */
export const amounts = (perCurrency: Record<string, number> | undefined): string =>
  Object.entries(perCurrency ?? {}).map(([currency, amount]) => money(amount, currency)).join(' + ') || '—';

/** Minutes as hours, e.g. 90 is "1:30" */
export const duration = (minutes: number): string => `${Math.floor(minutes / 60)}:${String(minutes % 60).padStart(2, '0')}`;

/** Reads "1:30", "1.5", "1,5" or "90m" as minutes. Returns 0 for anything else. */
export function parseDuration(text: string): number {
  const input = text.trim().toLowerCase();
  const clock = /^(\d{0,2}):([0-5]\d)$/.exec(input);
  if (clock) return Number(clock[1]) * 60 + Number(clock[2]);
  const minutes = /^(\d+) ?(m|min|м|мин)$/.exec(input);
  if (minutes) return Number(minutes[1]);
  return /^(\d+([.,]\d*)?|[.,]\d+) ?(h|ч)?$/.test(input) ? Math.round(parseFloat(input.replace(',', '.')) * 60) : 0;
}

/** The local date of a moment, e.g. "2026-12-31" */
export const dateOf = (moment: Date | number): string => new Date(moment).toLocaleDateString('sv-SE');
export const today = (): string => dateOf(Date.now());

export function addDays(date: string, days: number): string {
  const moved = new Date(`${date}T00:00:00Z`);
  moved.setUTCDate(moved.getUTCDate() + days);
  return moved.toISOString().slice(0, 10);
}

/** The Monday of the week of a date */
export const weekStart = (date: string): string => addDays(date, -((new Date(`${date}T00:00:00Z`).getUTCDay() + 6) % 7));

export const day = (date: string, options: Intl.DateTimeFormatOptions = { year: 'numeric', month: 'short', day: 'numeric' }): string =>
  new Date(`${date}T00:00:00Z`).toLocaleDateString(locale, { ...options, timeZone: 'UTC' });

export function badge(entry: Pick<TimeEntry, 'status' | 'invoiced'>): { variant: 'blue' | 'green' | 'red' | 'yellow' | 'gray'; label: string } {
  if (entry.invoiced) return { variant: 'green', label: label('invoiced', 'n') };
  return { variant: ({ draft: 'gray', submitted: 'yellow', approved: 'blue', rejected: 'red' } as const)[entry.status], label: label(entry.status, 'n') };
}

/** The places where a person can enter time: each of their positions on each project. */
export function assignments(projects: Project[], userId: string): { value: string; label: string }[] {
  return projects.flatMap((project) =>
    project.members
      .filter((member) => member.userId === userId)
      .map((member) => ({ value: `${project.id}/${member.positionId}`, label: `${project.name} (${project.clientName}) — ${member.positionName}` }))
  );
}

/** Names of deleted accounts are gone */
export const personName = (name: string): string => name || t('Deleted user');

/** The share of a total in percent */
export const share = (part: number, whole: number): number => (whole ? Math.round((part / whole) * 100) : 0);

/** Hours for a chart: per day, or per month if there are many days */
export function chartData(days: TimeReport['days']): { label: string; value: number }[] {
  const monthly = days.length > 31;
  const sums = new Map<string, number>();
  for (const { date, minutes } of days) {
    const key = monthly ? `${date.slice(0, 7)}-01` : date;
    sums.set(key, (sums.get(key) ?? 0) + minutes);
  }
  return [...sums].map(([date, minutes]) => ({ label: day(date, monthly ? { month: 'short', year: 'numeric' } : { day: 'numeric', month: 'short' }), value: Math.round(minutes / 6) / 10 }));
}

/** One row for each developer, project and position total, for a spreadsheet */
export function reportCsv(report: TimeReport): string {
  const currencies = [...new Set(Object.keys(report.total.value ?? {}))].sort();
  const hours = (minutes: number) => Math.round((minutes / 60) * 100) / 100;
  const cells = (row: TimeTotals) => [
    hours(row.minutes), hours(row.billableMinutes), hours(row.approvedMinutes), hours(row.invoicedMinutes),
    ...currencies.flatMap((currency) => [row.value?.[currency] ?? 0, row.invoiced?.[currency] ?? 0])
  ];
  return toCsv([
    [t('Developer'), t('Project'), t('Position'), t('Hours'), t('Billable'), t('Approved'), t('Invoiced'), ...currencies.flatMap((currency) => [t('Value ({0})', currency), t('Invoiced ({0})', currency)])],
    ...report.developers.flatMap((developer) => {
      const name = personName(developer.name);
      return [
        [name, '', '', ...cells(developer)],
        ...developer.projects.map((project) => [name, project.name, '', ...cells(project)]),
        ...developer.positions.map((position) => [name, '', position.name, ...cells(position)])
      ];
    })
  ]);
}

export const entryCount = (count: number): string => plural(count, '{0} entry', '{0} entries');
