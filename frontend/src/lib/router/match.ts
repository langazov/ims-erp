// Pure route building and matching. No DOM access, so it can be unit tested.

export type RouteParams = Record<string, string>;

export interface Route<T> {
  /** URL pattern, for example `/clients/[id]/edit` */
  pattern: string;
  segments: string[];
  value: T;
}

export interface RouteMatch<T> {
  route: Route<T>;
  params: RouteParams;
}

const PAGE_FILE = /\/plugins\/([^/]+)\/routes\/(?:(.*)\/)?Page\.svelte$/;

const isParam = (segment: string) => segment.startsWith('[') && segment.endsWith(']');

const split = (path: string) => path.split('/').filter(Boolean);

/** Static segments rank before params, so `/clients/new` wins over `/clients/[id]`. */
function compareRoutes(a: Route<unknown>, b: Route<unknown>): number {
  const length = Math.min(a.segments.length, b.segments.length);
  for (let i = 0; i < length; i++) {
    const difference = Number(isParam(a.segments[i])) - Number(isParam(b.segments[i]));
    if (difference !== 0) return difference;
  }
  return a.segments.length - b.segments.length;
}

export function createRoute<T>(pattern: string, value: T): Route<T> {
  return { pattern, segments: split(pattern), value };
}

/**
 * Turns `import.meta.glob` keys such as `/src/lib/plugins/clients/routes/[id]/Page.svelte`
 * into routes. `basePaths` overrides the URL prefix of a plugin, which defaults to its folder name.
 */
export function buildRoutes<T>(
  modules: Record<string, T>,
  basePaths: Record<string, string> = {}
): Route<T>[] {
  const routes: Route<T>[] = [];
  for (const [file, value] of Object.entries(modules)) {
    const match = PAGE_FILE.exec(file);
    if (!match) continue;
    const [, pluginId, rest] = match;
    const base = basePaths[pluginId] ?? `/${pluginId}`;
    routes.push(createRoute(rest ? `${base}/${rest}` : base, value));
  }
  return routes.sort(compareRoutes);
}

function decode(segment: string): string {
  try {
    return decodeURIComponent(segment);
  } catch {
    return segment;
  }
}

export function matchRoute<T>(routes: Route<T>[], pathname: string): RouteMatch<T> | null {
  const parts = split(pathname);

  for (const route of routes) {
    if (route.segments.length !== parts.length) continue;

    const params: RouteParams = {};
    const matches = route.segments.every((segment, i) => {
      if (isParam(segment)) {
        params[segment.slice(1, -1)] = decode(parts[i]);
        return true;
      }
      return segment === parts[i];
    });

    if (matches) return { route, params };
  }

  return null;
}
