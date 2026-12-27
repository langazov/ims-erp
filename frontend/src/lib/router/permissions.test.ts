import { get } from 'svelte/store';
import { beforeEach, describe, expect, it } from 'vitest';
import routes from '../../../../api/routes.json';
import groups from '../../../../internal/auth/groups.json';
import { auth } from '$lib/shared/stores/auth';
import { homePage, mayOpen, PAGE_PERMISSIONS } from './permissions';
import { pluginRoutes } from './routes';

function signInWith(...permissions: string[]) {
  localStorage.setItem('auth_state', JSON.stringify({ user: { id: '1', permissions }, tokens: { accessToken: 't' }, isAuthenticated: true }));
  auth.init();
}

describe('page permissions', () => {
  beforeEach(() => localStorage.clear());

  it('are set for every page and nothing else', () => {
    expect(Object.keys(PAGE_PERMISSIONS).sort()).toEqual(pluginRoutes.map((route) => route.pattern).sort());
  });

  it('exist on the server', () => {
    const known = new Set([...routes.map((route) => route.split(' ')[2]), ...Object.values(groups).flatMap((group) => group.scopes.map((scope) => scope.slice(4)))]);
    expect(Object.values(PAGE_PERMISSIONS).flat().filter((permission) => !known.has(permission))).toEqual([]);
  });

  it('decide what may be opened', () => {
    signInWith('client:read');
    expect(get(mayOpen)('/clients/7')).toBe(true);
    expect(get(mayOpen)('/clients/new?x=1')).toBe(false);
    expect(get(mayOpen)('/no-such-page')).toBe(true);
    expect(get(homePage)).toBe('/clients');
    signInWith('*');
    expect(get(mayOpen)('/clients/new')).toBe(true);
    expect(get(homePage)).toBe('/dashboard');
    signInWith();
    expect(get(homePage)).toBe('/settings');
  });

  it('give every group a home page', () => {
    for (const { scopes } of Object.values(groups)) {
      signInWith(...scopes.map((scope) => (scope === 'erp:admin' ? '*' : scope.slice(4))));
      expect(get(homePage)).not.toBe('/settings');
    }
  });
});
