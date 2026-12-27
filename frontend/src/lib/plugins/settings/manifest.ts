import { t } from '$lib/i18n';
import type { PluginManifest } from '$lib/core/types';

export const manifest: PluginManifest = {
  id: 'settings',
  name: t('Settings'),
  version: '1.0.0',
  description: t('settings module'),
  author: 'IMS Team',
  enabled: true,
  priority: 10
};
