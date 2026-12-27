import { t } from '$lib/i18n';
import type { PluginManifest } from '$lib/core/types';

export const manifest: PluginManifest = {
  id: 'menu',
  name: t('Modules'),
  version: '1.0.0',
  description: t('Module menu and navigation for accessing installed plugins'),
  author: 'IMS Team',
  icon: 'grid',

  permissions: [
    'storage:read',
    'routes:register'
  ],

  lifecycle: {
    onEnable: () => console.log('Menu plugin enabled'),
    onDisable: () => console.log('Menu plugin disabled')
  },

  priority: 1,
  enabled: true
};
