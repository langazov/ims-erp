import type { PluginManifest } from '$lib/core/types';

export const manifest: PluginManifest = {
  id: 'suppliers',
  name: 'Suppliers',
  version: '1.0.0',
  description: 'Companies that send you invoices',
  author: 'IMS Team',
  enabled: true,
  priority: 10
};
