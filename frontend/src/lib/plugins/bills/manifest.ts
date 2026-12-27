import { t } from '$lib/i18n';
import type { PluginManifest } from '$lib/core/types';

export const manifest: PluginManifest = {
  id: 'bills',
  name: t('Bills'),
  version: '1.0.0',
  description: t('Invoices from suppliers: approval, payment and VAT'),
  author: 'IMS Team',
  enabled: true,
  priority: 10
};
