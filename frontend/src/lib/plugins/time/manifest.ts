import { t } from '$lib/i18n';
import type { PluginManifest } from '$lib/core/types';

export const manifest: PluginManifest = {
  id: 'time',
  name: t('Time Tracking'),
  version: '1.0.0',
  description: t('Time on projects: approval, invoices and statistics'),
  author: 'IMS Team',
  enabled: true,
  priority: 10
};
