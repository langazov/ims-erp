import { t } from '$lib/i18n';
import type { OperationStatus, OperationType } from '$lib/shared/api/warehouse';

export const typeLabels: Record<OperationType, string> = {
  receipt: t('Receipt'),
  issue: t('Issue'),
  transfer: t('Transfer'),
  adjustment: t('Adjustment'),
  return: t('Return'),
  count: t('Count')
};

export const typeOptions = Object.entries(typeLabels).map(([value, label]) => ({ value, label }));

export const statusOptions = [
  { value: 'pending', label: t('Pending') },
  { value: 'in_progress', label: t('In progress') },
  { value: 'completed', label: t('Completed') },
  { value: 'cancelled', label: t('Cancelled') }
];

export function statusVariant(status: OperationStatus): 'green' | 'yellow' | 'blue' | 'red' {
  return ({ completed: 'green', in_progress: 'blue', pending: 'yellow', cancelled: 'red' } as const)[status];
}

/** What the quantity of an item does to the stock. */
export function quantityHint(type: OperationType): string {
  switch (type) {
    case 'adjustment':
      return t('Negative quantities remove stock');
    case 'count':
      return t('The quantity that was counted replaces the stock');
    case 'issue':
      return t('Removes stock from this warehouse');
    case 'transfer':
      return t('Moves stock to the other warehouse');
    default:
      return t('Adds stock to this warehouse');
  }
}

/** Says why a quantity does not fit the type of operation, or returns an empty string. */
export function quantityProblem(type: OperationType, quantity: number): string {
  if (!Number.isInteger(quantity)) return t('Enter a whole number');
  if (type === 'adjustment') return quantity === 0 ? t('Enter a quantity other than 0') : '';
  if (type === 'count') return quantity < 0 ? t('A count cannot be negative') : '';
  return quantity <= 0 ? t('Enter a quantity above 0') : '';
}
