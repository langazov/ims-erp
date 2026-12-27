import { describe, expect, it } from 'vitest';
import type { Payment } from '$lib/shared/api/payments';
import { amounts, disputeOver, kept, onItsWay, received, stripeVariant, totals } from './display';

const payment = (values: Partial<Payment>) => ({ amount: 100, refundedAmount: 0, lostAmount: 0, status: 'completed', currency: 'EUR', ...values }) as Payment;

describe('payments', () => {
  it('counts what is left after refunds and lost disputes', () => {
    expect(kept(payment({ amount: 0.3, refundedAmount: 0.1 }))).toBe(0.2);
    expect(kept(payment({ refundedAmount: 30, lostAmount: 100 }))).toBe(0);
    expect(received(payment({ lostAmount: 40 }))).toBe(60);
    expect(received(payment({ status: 'processing' }))).toBe(0);
    expect(onItsWay(payment({ status: 'processing' }))).toBe(100);
    expect(onItsWay(payment({ status: 'failed' }))).toBe(0);
  });

  it('never mixes currencies', () => {
    const sums = totals([payment({}), payment({ amount: 0.1 }), payment({ currency: 'USD', amount: 5 }), payment({ currency: 'GBP', amount: 0 })], received, (p) => p.currency);
    expect(sums).toEqual({ EUR: 100.1, USD: 5 });
    expect(amounts(sums)).toBe('€100.10 + $5.00');
    expect(amounts({})).toBe('—');
  });

  it('marks what needs attention', () => {
    expect(stripeVariant('needs_response')).toBe('red');
    expect(stripeVariant('under_review')).toBe('yellow');
    expect(stripeVariant('won')).toBe('green');
    expect(disputeOver('under_review')).toBe(false);
    expect(disputeOver('lost')).toBe(true);
  });
});
