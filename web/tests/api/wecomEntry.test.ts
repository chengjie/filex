import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { Router } from 'vue-router';

const auth = vi.hoisted(() => ({
  ready: true,
  isAuthenticated: false,
  isAdmin: false,
  fetchMe: vi.fn(),
  can: () => false,
}));
vi.mock('@/stores/auth', () => ({ useAuthStore: () => auth }));
vi.mock('@/lib/documentTitle', () => ({ applyDocumentTitle: vi.fn() }));
vi.mock('@/components/AdminLayout.vue', () => ({ default: { template: '<div />' } }));
vi.mock('@/views/Login.vue', () => ({ default: { template: '<div />' } }));
vi.mock('@/views/Explore.vue', () => ({ default: { template: '<div />' } }));
vi.mock('@/views/WecomExplore.vue', () => ({ default: { template: '<div />' } }));
vi.mock('@/views/Editor.vue', () => ({ default: { template: '<div />' } }));

let router: Router | undefined;
async function open(path: string) {
  window.history.replaceState({}, '', path);
  vi.resetModules();
  router = (await import('@/router')).default;
  return router;
}

beforeEach(() => {
  auth.isAuthenticated = false;
  auth.isAdmin = false;
});
afterEach(() => router?.options.history.destroy());

describe('WeCom entry navigation', () => {
  it('requires login for a deep link and restores its query and folder after login', async () => {
    const r = await open('/wecom/');
    const destination = '/explore?storage=Files#Files/docs';
    await r.push(destination);
    expect(r.currentRoute.value.name).toBe('login');
    expect(r.currentRoute.value.query.redirect).toBe(destination);
    expect(r.resolve(r.currentRoute.value).href).toContain('/wecom/login');
    auth.isAuthenticated = true;
    await r.push(r.currentRoute.value.query.redirect as string);
    expect(r.currentRoute.value.fullPath).toBe(destination);
    expect(r.resolve(r.currentRoute.value).href).toBe('/wecom' + destination);
  });

  it('keeps a signed-in ordinary user on the WeCom mount at the front door', async () => {
    auth.isAuthenticated = true;
    const r = await open('/wecom/');
    await r.push('/');
    expect(r.currentRoute.value.name).toBe('home');
    expect(r.resolve(r.currentRoute.value).href).toBe('/wecom/home');
    await r.push('/users');
    expect(r.currentRoute.value.name).toBe('home');
    expect(r.resolve(r.currentRoute.value).href).toBe('/wecom/home');
  });

  it('preserves a protected editor URL through login', async () => {
    const r = await open('/wecom/files/edit');
    const destination = '/files/edit?path=Files%3A%2F%2Fhello.txt&type=txt';
    await r.push(destination);
    expect(r.currentRoute.value.query.redirect).toBe(destination);
    auth.isAuthenticated = true;
    await r.push(destination);
    expect(r.currentRoute.value.name).toBe('files.edit');
    const editor = new URL(r.resolve(r.currentRoute.value).href, window.location.origin);
    expect(editor.pathname).toBe('/wecom/files/edit');
    expect(editor.searchParams.get('path')).toBe('Files://hello.txt');
    expect(editor.searchParams.get('type')).toBe('txt');
  });

  it.each(['/drive/', '/admin/'])('preserves existing routes and demo explorer on %s', async (base) => {
    const r = await open(base);
    expect(r.resolve({ name: 'home' }).href).toBe(base + 'home');
    expect(r.resolve({ name: 'explore' }).meta.public).toBe(true);
    expect(r.resolve({ name: 'files.edit' }).href).toBe(base + 'files/edit');
  });

  it('does not classify a similarly named path as WeCom', async () => {
    const r = await open('/wecom-other/');
    expect(r.resolve({ name: 'home' }).href).toBe('/admin/home');
  });
});
