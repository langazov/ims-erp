import { describe, expect, it } from 'vitest';
import type { Project, TimeReport } from '$lib/shared/api/time';
import { addDays, amounts, assignments, badge, chartData, dateOf, duration, parseDuration, reportCsv, share, weekStart } from './display';

describe('time', () => {
  it.each([
    ['1:30', 90], [':45', 45], ['08:00', 480], ['1.5', 90], ['1,25', 75], ['.5', 30], ['2', 120], ['2h', 120], ['2 ч', 120], ['90m', 90], ['20 мин', 20],
    ['', 0], ['1:75', 0], ['abc', 0], ['-1', 0], ['1.5.2', 0], ['.', 0]
  ])('reads %j as %i minutes', (text, minutes) => expect(parseDuration(text)).toBe(minutes));

  it('shows durations', () => {
    expect([duration(0), duration(65), duration(6000)]).toEqual(['0:00', '1:05', '100:00']);
    expect([share(1, 3), share(0, 0)]).toEqual([33, 0]);
  });

  it('knows the weeks', () => {
    expect(weekStart('2026-12-28')).toBe('2026-12-28');
    expect(weekStart('2027-01-03')).toBe('2026-12-28');
    expect(addDays('2026-12-31', 1)).toBe('2027-01-01');
    expect(addDays('2026-03-29', -1)).toBe('2026-03-28');
    expect(dateOf(new Date(2026, 0, 5, 23, 59))).toBe('2026-01-05');
  });

  it('shows amounts and statuses', () => {
    expect(amounts({ EUR: 10, USD: 5 })).toBe('€10.00 + $5.00');
    expect(amounts(undefined)).toBe('—');
    expect(badge({ status: 'approved', invoiced: true }).label).toBe('Invoiced');
    expect(badge({ status: 'rejected', invoiced: false })).toEqual({ variant: 'red', label: 'Rejected' });
  });

  it('offers every position of a person', () => {
    const member = (userId: string, positionId: string) => ({ userId, userName: '', positionId, positionName: positionId.toUpperCase() });
    const project = { id: 'p', name: 'Web', clientName: 'Acme', members: [member('ann', 'dev'), member('bob', 'dev'), member('ann', 'lead')] } as Project;
    expect(assignments([project], 'ann')).toEqual([
      { value: 'p/dev', label: 'Web (Acme) — DEV' },
      { value: 'p/lead', label: 'Web (Acme) — LEAD' }
    ]);
  });

  it('adds up long periods by month', () => {
    const days = Array.from({ length: 40 }, (_, i) => ({ date: addDays('2026-01-01', i), minutes: 60, billableMinutes: 0 }));
    expect(chartData(days)).toEqual([{ label: 'Jan 2026', value: 31 }, { label: 'Feb 2026', value: 9 }]);
    expect(chartData(days.slice(0, 2))).toEqual([{ label: 'Jan 1', value: 1 }, { label: 'Jan 2', value: 1 }]);
  });

  it('exports the report', () => {
    const totals = { minutes: 90, billableMinutes: 60, approvedMinutes: 60, invoicedMinutes: 0, value: { EUR: 50 }, invoiced: { EUR: 0 } };
    const group = { ...totals, id: '1', name: 'Web' };
    const report = { total: totals, projects: [], positions: [], days: [], developers: [{ ...group, name: '', days: 1, projects: [group], positions: [{ ...group, name: 'Lead' }] }] } as TimeReport;
    expect(reportCsv(report).split('\r\n')).toEqual([
      'Developer,Project,Position,Hours,Billable,Approved,Invoiced,Value (EUR),Invoiced (EUR)',
      'Deleted user,,,1.5,1,1,0,50,0',
      'Deleted user,Web,,1.5,1,1,0,50,0',
      'Deleted user,,Lead,1.5,1,1,0,50,0'
    ]);
  });
});
