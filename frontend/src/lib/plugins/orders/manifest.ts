import { t } from '$lib/i18n';
import type { PluginManifest } from '$lib/core/types';

export const manifest: PluginManifest = {
  id: 'orders',
  name: t('Orders'),
  version: '1.0.0',
  description: t('orders module'),
  author: 'IMS Team',
  enabled: true,
  priority: 10
};
