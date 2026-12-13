import type { LocationQuery, RouteLocationRaw } from 'vue-router';

/** An internal destination, never a caller-supplied URL. */
export function organizationReturn(query: LocationQuery, fallback: string): RouteLocationRaw {
  if (query.origin !== 'organizations') return { name: fallback };
  return { name: 'organizations', query: {
    group: typeof query.organization === 'string' ? query.organization : undefined,
    children: query.children === '0' ? '0' : undefined,
    q: typeof query.orgSearch === 'string' ? query.orgSearch : undefined,
    tab: query.orgTab === 'grants' ? 'grants' : undefined,
  } };
}
