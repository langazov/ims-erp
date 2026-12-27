import { t } from '$lib/i18n';
import type { PluginManifest } from '$lib/core/types';

export const manifest: PluginManifest = {
  id: 'suppliers',
  name: t('Suppliers'),
  version: '1.0.0',
  description: t('Companies that send you invoices'),
  author: 'IMS Team',
  enabled: true,
  priority: 10
};
