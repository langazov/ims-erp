import { t } from '$lib/i18n';
import type { PluginManifest } from '$lib/core/types';

export const manifest: PluginManifest = {
  id: 'inventory',
  name: t('Inventory'),
  version: '1.0.0',
  description: t('inventory module'),
  author: 'IMS Team',
  enabled: true,
  priority: 10
};
