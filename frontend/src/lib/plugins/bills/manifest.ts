import type { PluginManifest } from '$lib/core/types';

export const manifest: PluginManifest = {
  id: 'bills',
  name: 'Bills',
  version: '1.0.0',
  description: 'Invoices from suppliers: approval, payment and VAT',
  author: 'IMS Team',
  enabled: true,
  priority: 10
};
