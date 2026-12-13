import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest';
import { flushPromises, mount } from '@vue/test-utils';
import { createPinia, setActivePinia } from 'pinia';
import { createI18n } from 'vue-i18n';

import Login from '@/views/Login.vue';
import { useCapabilitiesStore } from '@/stores/capabilities';
import { AuthApi } from '@/api/auth';
import en from '@/locales/en.json';

vi.mock('@/api/captcha', () => ({ CaptchaPublicApi: { config: vi.fn().mockResolvedValue(null) } }));

vi.mock('@/api/branding', () => ({
  BrandingApi: { get: vi.fn().mockResolvedValue({}) },
}));

// startOidc() assigns this to window.location.href; a hash keeps happy-dom on
// the page.
vi.mock('@/api/auth', () => ({
  AuthApi: {
    me: vi.fn(),
    login: vi.fn(),
    logout: vi.fn(),
    oidcStartUrl: vi.fn(() => '#sso-started'),
  },
}));

let query: Record<string, string> = {};
vi.mock('vue-router', () => ({
  useRoute: () => ({ query }),
  useRouter: () => ({ push: vi.fn() }),
}));

async function mountLogin() {
  const caps = useCapabilitiesStore();
  caps.data = { ...caps.data, auth_drivers: ['local', 'oidc'], oidc_auto_redirect: false, auth_sso: [{id: "example-wecom", label: "Public"}, {id: "example-wecom-lan", label: "LAN"}] };
  caps.loaded = true;
  const i18n = createI18n({ legacy: false, locale: 'en', messages: { en } });
  const wrapper = mount(Login, {
    global: {
      plugins: [i18n],
      stubs: { LogoMark: true, Input: true, Checkbox: true },
    },
  });
  await flushPromises();
  return wrapper;
}

describe('single enterprise button with password fallback', () => {
  beforeEach(() => { setActivePinia(createPinia()); vi.clearAllMocks(); });
  afterEach(() => vi.unstubAllGlobals());
  it.each([
    ['https://files.example.org', 'lan', 'example-wecom'],
    ['http://192.0.2.10:5212', 'public', 'example-wecom-lan'],
    ['https://files.example.org', '', 'example-wecom'],
    ['http://192.0.2.10:5212', '', 'example-wecom-lan'],
  ])('uses %s instead of hint %s', async (origin, hint, instance) => {
    vi.stubGlobal('location', { origin, pathname: '/drive/login', href: origin + '/drive/login' });
    query = hint ? {network: hint} : {};
    const w = await mountLogin();
    const buttons = w.findAll('button.lg-btn--sso');
    expect(buttons).toHaveLength(1);
    expect(buttons[0].text()).toBe('企业微信登录');
    expect(w.find('#login-form').exists()).toBe(true);
    expect(AuthApi.oidcStartUrl).not.toHaveBeenCalled();
    await buttons[0].trigger('click');
    expect(AuthApi.oidcStartUrl).toHaveBeenCalledWith('oidc', '/drive/', {instance, realm: undefined});
    w.unmount();
  });
});
