import { t } from '$lib/i18n';
import type { PluginManifest } from '$lib/core/types';

export const manifest: PluginManifest = {
  id: 'users',
  name: t('Users'),
  version: '1.0.0',
  description: t('User management and access control'),
  author: 'IMS Team',
  icon: 'user',
  enabled: true,
  priority: 10
};
