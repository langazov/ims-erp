import type { PaymentMethod } from '$lib/shared/api/payments';

export const methodLabels: Record<PaymentMethod, string> = {
  bank_transfer: 'Bank Transfer',
  card: 'Card (terminal)',
  cash: 'Cash',
  check: 'Check',
  wire: 'Wire',
  stripe: 'Stripe (online)',
  paypal: 'PayPal'
};

/** Methods a payment can be recorded with. PayPal is not connected. */
export const methodOptions = (['bank_transfer', 'card', 'cash', 'check', 'wire', 'stripe'] as const).map((value) => ({
  value,
  label: methodLabels[value]
}));
