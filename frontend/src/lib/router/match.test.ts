import { describe, expect, it } from 'vitest';
import { buildRoutes, matchRoute } from './match';

const file = (path: string) => `/src/lib/plugins/${path}/Page.svelte`;

const routes = buildRoutes(
  {
    [file('clients/routes/[id]')]: 'detail',
    [file('clients/routes/[id]/edit')]: 'edit',
    [file('clients/routes')]: 'list',
    [file('clients/routes/new')]: 'new',
    [file('warehouse/routes/[id]/operations/new')]: 'new-operation',
    [file('menu/routes')]: 'modules',
    '/src/lib/plugins/clients/index.ts': 'ignored'
  },
  { menu: '/modules' }
);

const find = (path: string) => {
  const match = matchRoute(routes, path);
  return match && { value: match.route.value, params: match.params };
};

describe('matchRoute', () => {
  it.each([
    ['/clients', 'list', {}],
    ['/clients/', 'list', {}],
    ['/clients/42', 'detail', { id: '42' }],
    ['/clients/42/edit', 'edit', { id: '42' }],
    ['/warehouse/w1/operations/new', 'new-operation', { id: 'w1' }],
    ['/modules', 'modules', {}]
  ])('matches %s', (path, value, params) => {
    expect(find(path)).toEqual({ value, params });
  });

  it('prefers a static segment over a param', () => {
    expect(find('/clients/new')).toEqual({ value: 'new', params: {} });
  });

  it('decodes params and tolerates malformed encoding', () => {
    expect(find('/clients/a%20b')?.params).toEqual({ id: 'a b' });
    expect(find('/clients/%E0%A4%A')?.params).toEqual({ id: '%E0%A4%A' });
  });

  it.each(['/', '/nope', '/clients/1/2/3', '/menu'])('returns null for %s', (path) => {
    expect(find(path)).toBeNull();
  });

  it('ignores files that are not pages', () => {
    expect(routes).toHaveLength(6);
  });
});
