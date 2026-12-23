import { describe, expect, it } from 'vitest';
import { matchRoute } from './match';
import { pluginRoutes, publicRoutes } from './routes';

const sources = import.meta.glob<string>(['/src/**/*.svelte', '!/src/**/*.test.*'], {
  query: '?raw',
  import: 'default',
  eager: true
});

// goto('/x'), goto(`/x/${id}`), href="/x/{id}", href: '/x'
const LINK = /(?:goto\(\s*|href=|href:\s*)(["'`])(\/[^"'`]*)\1/g;

/** Linked pages that are not built yet. Remove an entry when its page is added. */
const NOT_BUILT: string[] = [];

/** `/payments/new` must not count as a match for `/payments/[id]`. */
function hasPage(path: string): boolean {
  const match = matchRoute([...publicRoutes, ...pluginRoutes], path);
  return match !== null && !Object.values(match.params).includes('new');
}

const links = Object.entries(sources).flatMap(([file, source]) =>
  [...source.matchAll(LINK)].map((match) => ({
    file: file.replace('/src/', ''),
    path: match[2].replace(/\$?\{[^}]*\}/g, 'some-id').split(/[?#]/)[0]
  }))
);

describe('in-app links', () => {
  it('finds links to check', () => {
    expect(links.length).toBeGreaterThan(50);
  });

  it('all lead to a page', () => {
    const dead = links
      .filter(({ path }) => path !== '/' && !hasPage(path) && !NOT_BUILT.includes(path))
      .map(({ file, path }) => `${path}  (${file})`);
    expect([...new Set(dead)]).toEqual([]);
  });

  it('has no stale NOT_BUILT entries', () => {
    expect(NOT_BUILT.filter(hasPage)).toEqual([]);
  });
});
