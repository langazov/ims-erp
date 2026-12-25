import { describe, expect, it } from 'vitest';
import type { Bill, VatLedger } from '$lib/shared/api/bills';
import { billForm, billProblem, emptyBill, ledgerCsv, newRow, suggestedPeriod, toBillInput, totalOf, vatOf } from './form';

describe('bills', () => {
  it('works out VAT and total', () => {
    const row = { ...newRow(), taxable: 33.33 };
    expect(vatOf(row)).toBe(6.67);
    expect(totalOf([{ ...row, tax: 6.67 }, { ...newRow(), rate: 0, taxable: 5 }])).toBe(45);
  });

  it('says what is missing', () => {
    const form = emptyBill('2026-12-01');
    expect(billProblem(form)).toContain('supplier');
    form.supplierId = 's1';
    expect(billProblem(form)).toContain('number');
    form.number = '7';
    expect(billProblem(form)).toContain('net amount');
    form.rows[0].taxable = 10;
    expect(billProblem(form)).toBe('');
    form.rows[0].rate = 0;
    expect(billProblem(form)).toContain('no VAT');
  });

  it('reads and writes the same amounts', () => {
    const vatBreakdown = [{ category: 'S' as const, rate: 20, taxable: 100, tax: 20, reason: '' }, { category: 'E' as const, rate: 0, taxable: 5, tax: 0, reason: 'x' }];
    const bill = { supplierId: 's1', type: 'standard', number: '7', issueDate: '2026-12-01T00:00:00Z', dueDate: null, supplyDate: null, currency: 'EUR', iban: '', paymentReference: '', purchaseOrder: '', notes: '', vatBreakdown } as unknown as Bill;
    const input = toBillInput(billForm(bill));
    expect(input.vatBreakdown).toEqual(vatBreakdown.map(({ reason, ...vat }) => vat));
    expect(input.issueDate).toBe('2026-12-01');
    expect(input).not.toHaveProperty('rows');
  });

  it('suggests a month in which the VAT can be deducted', () => {
    expect(suggestedPeriod('2026-11-30', '2026-12-25')).toBe('2026-12');
    expect(suggestedPeriod('2027-01-02', '2026-12-25')).toBe('2027-01');
    expect(suggestedPeriod('2024-03-02', '2026-12-25')).toBe('2025-03');
  });

  it('exports the purchase ledger', () => {
    const amounts = { fullBase: 100, fullVat: 20, partialBase: 0, partialVat: 0, noCreditBase: 0, noCreditVat: 0, selfAssessedBase: 0 };
    const ledger: VatLedger = { period: '2026-12', currency: 'EUR', total: amounts, entries: [{ ...amounts, id: '1', number: '7', type: 'credit_note', issueDate: '2026-12-01T00:00:00Z', supplier: '=Farm', vatNumber: 'BG1' }] };
    expect(ledgerCsv(ledger).split('\r\n')[1]).toBe("2026-12-01,Credit note,7,'=Farm,BG1,100.00,20.00,0.00,0.00,0.00,0.00,0.00");
  });
});
