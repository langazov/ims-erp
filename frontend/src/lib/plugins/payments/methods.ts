import { t } from '$lib/i18n';
import type { PaymentMethod } from '$lib/shared/api/payments';

export const methodLabels: Record<PaymentMethod, string> = {
  bank_transfer: t('Bank Transfer'),
  card: t('Card (terminal)'),
  cash: t('Cash'),
  check: t('Check##payment'),
  wire: t('Wire'),
  stripe: t('Stripe (online)'),
  paypal: 'PayPal'
};

/** Methods a payment can be recorded with. PayPal is not connected. */
export const methodOptions = (['bank_transfer', 'card', 'cash', 'check', 'wire', 'stripe'] as const).map((value) => ({
  value,
  label: methodLabels[value]
}));
