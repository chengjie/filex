import { appBase } from '@brftech/filex-core';
// Entry selection is explicit, never inferred from the browser user agent.
export const ADMIN_BASE = '/admin/';
export const USER_BASE = '/drive/';
export const WECOM_BASE = '/wecom/';

export function resolveUiMount(pathname: string): string {
  const root = appBase();
  if (root && pathname.startsWith(root + '/')) pathname = pathname.slice(root.length);
  for (const base of [WECOM_BASE, USER_BASE]) {
    if (pathname === base.slice(0, -1) || pathname.startsWith(base)) return base;
  }
  return ADMIN_BASE;
}

export const mountBase = resolveUiMount(
  typeof window === 'undefined' ? '' : window.location.pathname,
);
export const isWecomEntry = mountBase === WECOM_BASE;
