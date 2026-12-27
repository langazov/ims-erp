import type { PluginDefinition } from '$lib/core/types';
import { manifest } from './manifest';

const timePlugin: PluginDefinition = {
  manifest,

  async setup(context) {
    context.logger.info('time plugin initializing...');
  }
};

export default timePlugin;
