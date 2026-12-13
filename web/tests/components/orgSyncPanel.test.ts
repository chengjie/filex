import { mount, flushPromises } from '@vue/test-utils';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { createI18n } from 'vue-i18n';
import OrgSyncPanel from '@/components/OrgSyncPanel.vue';
import zh from '../helpers/chinesePack';

const mocks = vi.hoisted(() => ({ get: vi.fn(), post: vi.fn() }));
vi.mock('@/api/client', () => ({ api: mocks }));
const base = { configured: true, running: false, state: 'success', interval_seconds: 300, users: 2, groups: 1, created: 1, disabled: 0, missing: 0, protected: 0, last_success_at: '2026-09-24T01:00:00Z' };
function render() { return mount(OrgSyncPanel, { global: { plugins: [createI18n({ legacy: false, locale: 'zh-CN', messages: { 'zh-CN': zh } })] } }); }
describe('Organization sync status and retry', () => {
  beforeEach(() => { vi.resetAllMocks(); mocks.get.mockResolvedValue({ data: base }); });
  it('shows counts and allows a manual retry followed by directory refresh', async () => {
    mocks.post.mockResolvedValue({ data: base });
    const w = render(); await flushPromises();
    expect(w.text()).toContain('2 位用户、1 个组');
    await w.findAll('button').find(b => b.text().includes('立即同步'))!.trigger('click'); await flushPromises();
    expect(mocks.post).toHaveBeenCalledWith('/admin/org-sync/run', undefined, { timeout: 130000 });
    expect(w.emitted('synced')).toHaveLength(1);
  });
  it('disables execution before configuration', async () => {
    mocks.get.mockResolvedValue({ data: { ...base, configured: false, state: 'not_configured' } });
    const w = render(); await flushPromises();
    expect(w.text()).toContain('尚未配置');
    expect(w.findAll('button')[1].attributes('disabled')).toBeDefined();
  });
  it('keeps a failed manual attempt visible even when the status read succeeds', async () => {
    mocks.post.mockRejectedValue(new Error('network'));
    const w = render(); await flushPromises();
    await w.findAll('button')[1].trigger('click'); await flushPromises();
    expect(w.find('[role="alert"]').text()).toContain('无法读取或执行同步');
    expect(w.emitted('synced')).toBeUndefined();
  });
  it('shows preserved missing entries and a sanitized upstream failure', async () => {
    mocks.get.mockResolvedValue({ data: { ...base, state: 'failed', error: 'upstream_unavailable', missing: 3 } });
    const w = render(); await flushPromises();
    expect(w.text()).toContain('3 个用户或组未出现在快照中');
    expect(w.text()).toContain('无法读取 Casdoor');
  });
  it('does not display the platform controls to a tenant administrator', async () => {
    mocks.get.mockRejectedValue({ response: { status: 403 } });
    const w = render(); await flushPromises(); expect(w.find('section').exists()).toBe(false);
  });
});
