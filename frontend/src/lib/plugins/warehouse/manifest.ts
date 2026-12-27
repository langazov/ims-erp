import { t } from '$lib/i18n';
import type { PluginManifest } from '$lib/core/types';

export const manifest: PluginManifest = {
  id: 'warehouse',
  name: t('Warehouse'),
  version: '1.0.0',
  description: t('warehouse module'),
  author: 'IMS Team',
  enabled: true,
  priority: 10
};
