import { t } from '$lib/i18n';
import { writable, derived } from 'svelte/store';
import type { PluginStores, PluginInstance } from '$lib/core/types';

interface MenuState {
  modules: ModuleInfo[];
  expandedCategories: string[];
  searchQuery: string;
  loading: boolean;
  error: string | null;
}

export interface ModuleInfo {
  id: string;
  name: string;
  version: string;
  description: string;
  author?: string;
  icon?: string;
  status: PluginInstance['status'];
  priority: number;
  category: string;
  route?: string;
}

const initialState: MenuState = {
  modules: [],
  expandedCategories: [],
  searchQuery: '',
  loading: false,
  error: null
};

const categoryOf: Record<string, string> = {
  dashboard: 'Core', menu: 'Core',
  clients: 'Management', users: 'Management', products: 'Management',
  inventory: 'Operations', warehouse: 'Operations', orders: 'Operations', invoices: 'Operations', payments: 'Operations', bank: 'Operations', bills: 'Operations', suppliers: 'Operations', time: 'Operations',
  settings: 'Settings', documents: 'Settings'
};

export const categoryOrder = ['Core', 'Management', 'Operations', 'Settings', 'Other'];

/** The categories as the pages show them */
export const categoryNames: Record<string, string> = {
  Core: t('Core'),
  Management: t('Management'),
  Operations: t('Operations'),
  Settings: t('Settings'),
  Other: t('Other')
};

/** What the pages show about an installed plugin. */
export function moduleInfo(plugin: PluginInstance): ModuleInfo {
  const { manifest } = plugin;
  return {
    id: manifest.id,
    name: manifest.name,
    version: manifest.version,
    description: manifest.description,
    author: manifest.author,
    icon: typeof manifest.icon === 'string' ? manifest.icon : undefined,
    status: plugin.status,
    priority: manifest.priority || 0,
    category: categoryOf[manifest.id] ?? 'Other',
    route: plugin.routes?.basePath
  };
}

function createMenuStore() {
  const { subscribe, set, update } = writable<MenuState>(initialState);

  return {
    subscribe,

    loadModules(plugins: PluginInstance[]) {
      update(state => ({ ...state, modules: plugins.map(moduleInfo) }));
    },

    setSearchQuery(query: string) {
      update(state => ({ ...state, searchQuery: query }));
    },

    toggleCategory(category: string) {
      update(state => {
        const expanded = state.expandedCategories.includes(category)
          ? state.expandedCategories.filter(c => c !== category)
          : [...state.expandedCategories, category];
        return { ...state, expandedCategories: expanded };
      });
    },

    expandAll() {
      update(state => ({
        ...state,
        expandedCategories: categoryOrder
      }));
    },

    collapseAll() {
      update(state => ({
        ...state,
        expandedCategories: []
      }));
    },

    clearError() {
      update(state => ({ ...state, error: null }));
    },

    reset() {
      set(initialState);
    }
  };
}

export const menuStore = createMenuStore();

export const stores: PluginStores = {
  readable: {
    modules: derived(menuStore, $state => $state.modules),
    searchQuery: derived(menuStore, $state => $state.searchQuery),
    expandedCategories: derived(menuStore, $state => $state.expandedCategories),
    loading: derived(menuStore, $state => $state.loading),
    error: derived(menuStore, $state => $state.error)
  },
  writable: {}
};
