import { readonly, writable } from 'svelte/store';
import { matchRoute, type Route, type RouteParams } from './match';
import { pluginRoutes, publicRoutes, type PageLoader } from './routes';

export interface PageState {
  url: URL;
  params: RouteParams;
  /** The matched route, or null when the URL matches no page. */
  route: Route<PageLoader> | null;
  /** True for pages that need no sign-in, such as the login page. */
  isPublic: boolean;
}

export interface GotoOptions {
  replaceState?: boolean;
}

/** Old or shortened paths, mapped to the page that now serves them. */
const REDIRECTS: Record<string, string> = { '/': '/dashboard' };

function resolve(url: URL): PageState {
  const publicMatch = matchRoute(publicRoutes, url.pathname);
  const match = publicMatch ?? matchRoute(pluginRoutes, url.pathname);
  return {
    url,
    params: match?.params ?? {},
    route: match?.route ?? null,
    isPublic: publicMatch !== null
  };
}

function currentUrl(): URL {
  const url = new URL(window.location.href);
  const target = REDIRECTS[url.pathname];
  if (target) {
    url.pathname = target;
    window.history.replaceState(window.history.state, '', url);
  }
  return url;
}

const state = writable<PageState>(resolve(currentUrl()));

/** Current URL, params and matched route. */
export const page = readonly(state);

/** Navigates within the app without a page load. URLs on other origins load normally. */
export async function goto(target: string | URL, options: GotoOptions = {}): Promise<void> {
  const url = new URL(target, window.location.href);
  if (url.origin !== window.location.origin) {
    window.location.assign(url);
    return;
  }

  if (options.replaceState || url.href === window.location.href) {
    window.history.replaceState(null, '', url);
  } else {
    window.history.pushState(null, '', url);
  }
  state.set(resolve(currentUrl()));
  if (!url.hash) window.scrollTo(0, 0);
}

function handleClick(event: MouseEvent): void {
  if (event.defaultPrevented || event.button !== 0) return;
  if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;

  const link = (event.target as Element | null)?.closest?.('a[href]') as HTMLAnchorElement | null;
  if (!link || link.hasAttribute('download')) return;
  if (link.target && link.target !== '_self') return;

  const url = new URL(link.href, window.location.href);
  if (url.origin !== window.location.origin) return;
  // Leave in-page anchors to the browser
  if (url.hash && url.pathname === window.location.pathname && url.search === window.location.search) return;

  event.preventDefault();
  void goto(url);
}

/** Starts handling link clicks and back/forward. Returns a function that stops it. */
export function startRouter(): () => void {
  const handlePopState = () => state.set(resolve(currentUrl()));
  document.addEventListener('click', handleClick);
  window.addEventListener('popstate', handlePopState);
  return () => {
    document.removeEventListener('click', handleClick);
    window.removeEventListener('popstate', handlePopState);
  };
}
