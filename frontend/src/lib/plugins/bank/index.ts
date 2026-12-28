import type { PluginDefinition } from '$lib/core/types';
import { manifest } from './manifest';

const bankPlugin: PluginDefinition = {
  manifest,

  async setup(context) {
    context.logger.info('bank plugin initializing...');
  }
};

export default bankPlugin;
