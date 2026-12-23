import { describe as group, expect, it } from 'vitest';
import { activityUrl, describe } from './activity';

group('activity', () => {
  it('describes changes', () => {
    expect(describe({ module: 'order', action: 'confirmed', entityName: 'ORD-1', detail: '' })).toBe('Order ORD-1 confirmed');
    expect(describe({ module: 'client', action: 'credit_limit_changed', entityName: 'Acme', detail: '500.00' })).toBe('Client Acme credit limit changed (500.00)');
    expect(describe({ module: 'user', action: 'role_created', entityName: 'Clerk', detail: '' })).toBe('Role created: Clerk');
  });

  it('links only to records that still have a page', () => {
    expect(activityUrl({ module: 'order', action: 'created', entityId: 'a1' })).toBe('/orders/a1');
    expect(activityUrl({ module: 'order', action: 'deleted', entityId: 'a1' })).toBe('');
    expect(activityUrl({ module: 'warehouse', action: 'operation_created', entityId: 'a1' })).toBe('');
    expect(activityUrl({ module: 'client', action: 'updated', entityId: '00000000-0000-0000-0000-000000000000' })).toBe('');
    expect(activityUrl({ module: 'inventory', action: 'count_created', entityId: 'a1' })).toBe('');
  });
});
