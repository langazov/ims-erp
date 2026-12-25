import { describe, expect, it } from 'vitest';
import { grants, permissionModules } from './permissions';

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
    const [clients, payments, other] = permissionModules({ modules: ['client', 'payment', 'new'], actions: ['read', 'delete'] });
    expect(clients.permissions[0]).toEqual({ id: 'client:read', name: 'View', description: 'View clients' });
    expect(payments.permissions[1].name).toBe('Refund and cancel');
    expect(other.name).toBe('new');
  });
});
