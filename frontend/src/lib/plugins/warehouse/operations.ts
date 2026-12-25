import type { OperationStatus, OperationType } from '$lib/shared/api/warehouse';

export const typeLabels: Record<OperationType, string> = {
  receipt: 'Receipt',
  issue: 'Issue',
  transfer: 'Transfer',
  adjustment: 'Adjustment',
  return: 'Return',
  count: 'Count'
};

export const typeOptions = Object.entries(typeLabels).map(([value, label]) => ({ value, label }));

export const statusOptions = [
  { value: 'pending', label: 'Pending' },
  { value: 'in_progress', label: 'In progress' },
  { value: 'completed', label: 'Completed' },
  { value: 'cancelled', label: 'Cancelled' }
];

export function statusVariant(status: OperationStatus): 'green' | 'yellow' | 'blue' | 'red' {
  return ({ completed: 'green', in_progress: 'blue', pending: 'yellow', cancelled: 'red' } as const)[status];
}

/** What the quantity of an item does to the stock. */
export function quantityHint(type: OperationType): string {
  switch (type) {
    case 'adjustment':
      return 'Negative quantities remove stock';
    case 'count':
      return 'The quantity that was counted replaces the stock';
    case 'issue':
      return 'Removes stock from this warehouse';
    case 'transfer':
      return 'Moves stock to the other warehouse';
    default:
      return 'Adds stock to this warehouse';
  }
}

/** Says why a quantity does not fit the type of operation, or returns an empty string. */
export function quantityProblem(type: OperationType, quantity: number): string {
  if (!Number.isInteger(quantity)) return 'Enter a whole number';
  if (type === 'adjustment') return quantity === 0 ? 'Enter a quantity other than 0' : '';
  if (type === 'count') return quantity < 0 ? 'A count cannot be negative' : '';
  return quantity <= 0 ? 'Enter a quantity above 0' : '';
}
