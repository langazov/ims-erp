import { t } from '$lib/i18n';
import type { PluginManifest } from '$lib/core/types';

export const manifest: PluginManifest = {
  id: 'products',
  name: t('Products'),
  version: '1.0.0',
  description: t('products module'),
  author: 'IMS Team',
  enabled: true,
  priority: 10
};
