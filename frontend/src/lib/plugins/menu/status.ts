/** The badge colour for the state of a plugin. */
export function statusVariant(status: string): 'green' | 'gray' | 'red' {
  if (status === 'enabled' || status === 'loaded') return 'green';
  return status === 'error' ? 'red' : 'gray';
}
