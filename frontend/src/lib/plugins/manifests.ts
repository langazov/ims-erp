import type { PluginManifestEntry } from '$lib/core';

/** Built-in plugins, in load order. */
const BUILTIN_PLUGINS = [
  'dashboard',
  'menu',
  'clients',
  'users',
  'products',
  'inventory',
  'warehouse',
  'orders',
  'invoices',
  'payments',
  'bank',
  'bills',
  'suppliers',
  'time',
  'documents',
  'settings'
];

/** Built-in plugins plus any external ones listed in `VITE_EXTERNAL_PLUGINS`. */
export function getPluginManifests(): PluginManifestEntry[] {
  const builtin = BUILTIN_PLUGINS.map(
    (id): PluginManifestEntry => ({ id, source: { type: 'builtin', path: id }, enabled: true })
  );

  const external = (import.meta.env.VITE_EXTERNAL_PLUGINS ?? '')
    .split(',')
    .map((url) => url.trim().replace(/\/$/, ''))
    .filter(Boolean)
    .map((url): PluginManifestEntry => ({
      id: url,
      source: { type: 'external', url: `${url}/index.js` },
      enabled: true
    }));

  return [...builtin, ...external];
}
