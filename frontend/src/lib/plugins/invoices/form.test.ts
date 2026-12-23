import { describe, expect, it } from 'vitest';
import { dueDateFor, fromItems, newLine, termFor, toItems, totals } from './form';

describe('invoice form', () => {
  it('counts due dates in whole days, also across a clock change', () => {
    expect(dueDateFor('2026-03-01', 'net30')).toBe('2026-03-31');
    expect(dueDateFor('2026-10-20', 'net15')).toBe('2026-11-04');
    expect(dueDateFor('2026-01-31', 'immediate')).toBe('2026-01-31');
    expect(dueDateFor('2026-01-31', 'custom')).toBeUndefined();
    expect(dueDateFor('', 'net30')).toBeUndefined();
  });

  it('recognises the term of a saved invoice', () => {
    expect(termFor('2026-03-01', '2026-03-31')).toBe('net30');
    expect(termFor('2026-03-01', '2026-03-20')).toBe('custom');
  });

  it('sends discounts as amounts and leaves unfinished lines out', () => {
    const lines = [{ ...newLine(), description: ' Work ', quantity: 3, unitPrice: 33.33, discount: 10, taxRate: 20 }, newLine()];
    expect(toItems(lines)).toEqual([{ description: 'Work', quantity: 3, unitPrice: 33.33, discount: 10, taxRate: 20, productId: null }]);
    expect(totals(lines).total).toBeCloseTo(107.99);
  });

  it('keeps discount, tax and product when an invoice is opened and saved', () => {
    const item = { description: 'Bolt', quantity: 7, unitPrice: 3.19, discount: 1.37, taxRate: 9, productId: 'p1', total: 20.96 };
    const { total, ...input } = item;
    expect(toItems(fromItems([item]))).toEqual([input]);
  });

  it('treats an emptied number field as zero', () => {
    expect(totals([{ ...newLine(), quantity: null, unitPrice: null }]).total).toBe(0);
  });
});
