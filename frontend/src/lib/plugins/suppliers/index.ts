import type { PluginDefinition } from '$lib/core/types';
import { manifest } from './manifest';

const suppliersPlugin: PluginDefinition = {
  manifest,

  async setup(context) {
    context.logger.info('suppliers plugin initializing...');
  }
};

export default suppliersPlugin;
