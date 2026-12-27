import { describe, expect, it } from 'vitest';
import { grants } from '$lib/shared/stores/permissions';
import { permissionModules } from './permissions';

describe('permissions', () => {
  it('understands wildcards the way the server does', () => {
    expect(grants(['*'], 'user:delete')).toBe(true);
    expect(grants(['*:read'], 'client:read')).toBe(true);
    expect(grants(['*:read'], 'client:write')).toBe(false);
    expect(grants(['client:*'], 'client:write')).toBe(true);
    expect(grants(['client:write'], 'client:write')).toBe(true);
    expect(grants([], 'client:read')).toBe(false);
  });

  it('describes every permission', () => {
    const [clients, payments, other] = permissionModules({
      modules: [{ name: 'client', actions: ['read'] }, { name: 'payment', actions: ['read', 'refund'] }, { name: 'new', actions: ['odd'] }]
    });
    expect(clients.permissions).toEqual([{ id: 'client:read', name: 'View', description: 'View clients' }]);
    expect(payments.permissions[1].name).toBe('Refund');
    expect(other).toMatchObject({ name: 'new', permissions: [{ id: 'new:odd', name: 'odd' }] });
  });
});
