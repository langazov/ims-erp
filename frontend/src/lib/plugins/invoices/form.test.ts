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
    expect(toItems(lines)).toEqual([{ description: 'Work', quantity: 3, unitPrice: 33.33, discount: 10, taxRate: 20, productId: null, projectId: null, unitCode: 'C62', vatCategory: 'S', vatReason: '' }]);
    expect(totals(lines).total).toBeCloseTo(107.99);
  });

  it('keeps discount, tax and product when an invoice is opened and saved', () => {
    const item = { id: 'l1', description: 'Bolt', quantity: 7, unitPrice: 3.19, discount: 1.37, taxRate: 9, productId: 'p1', projectId: 'w1', unitCode: 'KGM', vatCategory: 'S' as const, vatReason: '', creditedQuantity: 0, total: 20.96 };
    const { id, total, creditedQuantity, ...input } = item;
    expect(toItems(fromItems([item]))).toEqual([input]);
  });

  it('rounds VAT once per rate, like the server', () => {
    const pen = () => ({ ...newLine(), description: 'Pen', unitPrice: 0.33, taxRate: 20 });
    const sum = totals([pen(), pen(), pen(), pen(), { ...newLine(), description: 'Book', unitPrice: 10, taxRate: 9 }]);
    expect(sum.tax).toBeCloseTo(1.16);
    expect(sum.total).toBeCloseTo(12.48);
  });

  it('keeps the reason for no VAT only while there is no VAT', () => {
    const line = { ...newLine(), description: 'Care', vatCategory: 'E' as const, vatReason: 'Article 132' };
    expect(toItems([line])[0]).toMatchObject({ vatCategory: 'E', vatReason: 'Article 132' });
    expect(toItems([{ ...line, taxRate: 20 }])[0]).toMatchObject({ vatCategory: 'S', vatReason: '' });
    expect(toItems([{ ...line, vatCategory: 'AE' }])[0]).toMatchObject({ vatCategory: 'AE', vatReason: '' });
  });

  it('treats an emptied number field as zero', () => {
    expect(totals([{ ...newLine(), quantity: null, unitPrice: null }]).total).toBe(0);
  });
});
