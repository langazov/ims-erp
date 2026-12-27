import { t } from '$lib/i18n';
import type { PluginManifest } from '$lib/core/types';

export const manifest: PluginManifest = {
  id: 'invoices',
  name: t('Invoices'),
  version: '1.0.0',
  description: t('invoices module'),
  author: 'IMS Team',
  enabled: true,
  priority: 10
};
