import type { PluginDefinition } from '$lib/core/types';
import { manifest } from './manifest';

const billsPlugin: PluginDefinition = {
  manifest,

  async setup(context) {
    context.logger.info('bills plugin initializing...');
  }
};

export default billsPlugin;
