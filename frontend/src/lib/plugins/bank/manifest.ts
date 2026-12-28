import { t } from '$lib/i18n';
import type { PluginManifest } from '$lib/core/types';

export const manifest: PluginManifest = {
  id: 'bank',
  name: t('Bank'),
  version: '1.0.0',
  description: t('Bank accounts and their transactions'),
  author: 'IMS Team',
  enabled: true,
  priority: 10
};
