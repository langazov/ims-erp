import { t } from '$lib/i18n';
import type { PluginManifest } from '$lib/core/types';

export const manifest: PluginManifest = {
  id: 'payments',
  name: t('Payments'),
  version: '1.0.0',
  description: t('payments module'),
  author: 'IMS Team',
  enabled: true,
  priority: 10
};
