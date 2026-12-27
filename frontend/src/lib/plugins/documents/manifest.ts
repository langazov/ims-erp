import { t } from '$lib/i18n';
import type { PluginManifest } from '$lib/core/types';

export const manifest: PluginManifest = {
  id: 'documents',
  name: t('Documents'),
  version: '1.0.0',
  description: t('documents module'),
  author: 'IMS Team',
  enabled: true,
  priority: 10
};
