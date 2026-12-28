import { describe, expect, it } from 'vitest';
import { day, iban, money } from './display';

describe('bank', () => {
  it('shows accounts, days and amounts', () => {
    expect(iban('BG80BNBG96611020345678')).toBe('BG80 BNBG 9661 1020 3456 78');
    expect(iban('BG80BNBG')).toBe('BG80 BNBG');
    expect(iban('')).toBe('');
    expect(day('2026-03-01T00:00:00Z')).toBe('Mar 1, 2026');
    expect(money(-1.5, 'EUR')).toBe('-€1.50');
  });
});
