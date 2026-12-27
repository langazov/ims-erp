import type { Component } from 'svelte';
import { buildRoutes, createRoute, type Route } from './match';

export type PageLoader = () => Promise<{ default: Component<any> }>;

/** Plugins whose URL prefix differs from their folder name. */
const BASE_PATHS: Record<string, string> = {
  menu: '/modules'
};

/** Pages rendered without the app shell and without signing in. */
export const publicRoutes: Route<PageLoader>[] = [
  createRoute<PageLoader>('/login', () => import('../../pages/Login.svelte')),
  createRoute<PageLoader>('/forgot-password', () => import('../../pages/ForgotPassword.svelte')),
  createRoute<PageLoader>('/reset-password', () => import('../../pages/ResetPassword.svelte')),
  createRoute<PageLoader>('/pay/[token]', () => import('../../pages/Pay.svelte'))
];

/** Every `Page.svelte` under a plugin's `routes` folder. Vite bundles each as its own chunk. */
export const pluginRoutes: Route<PageLoader>[] = buildRoutes(
  import.meta.glob<{ default: Component<any> }>('/src/lib/plugins/*/routes/**/Page.svelte'),
  BASE_PATHS
);
