import { mount, flushPromises } from '@vue/test-utils';
import { beforeEach, expect, it, vi } from 'vitest';
import { createI18n } from 'vue-i18n';
import DirectorySync from '@/views/DirectorySync.vue';
import zh from '../helpers/chinesePack';

const mocks = vi.hoisted(() => ({ get: vi.fn(), put: vi.fn(), post: vi.fn() }));
vi.mock('@/api/client', () => ({ api: mocks }));
const base = { issuer: 'https://directory.test', client_id: 'directory-app', organization: 'company', provider_id: 1,
  interval_seconds: 300, enabled: false, read_only: false, source_locked: false, secret_configured: true,
  encryption_ready: true, targets: [{ id: 1, name: '默认组织' }] };
function render() {
  return mount(DirectorySync, { global: { stubs: { OrgSyncPanel: true }, plugins: [createI18n({ legacy: false, locale: 'zh-CN', messages: { 'zh-CN': zh } })] } });
}
beforeEach(() => { vi.resetAllMocks(); mocks.get.mockResolvedValue({ data: { ...base } }); mocks.put.mockResolvedValue({ data: { ok: true } }); });
it('loads independent credentials, retains the masked secret and saves without using login configuration', async () => {
  const w = render(); await flushPromises();
  expect(w.text()).toContain('与登录认证分开管理');
  expect(w.find('input[type=password]').element.value).toBe('');
  await w.find('input[type=number]').setValue('600');
  await w.find('form').trigger('submit'); await flushPromises();
  expect(mocks.put).toHaveBeenCalledWith('/admin/org-sync/config', expect.objectContaining({
    issuer: 'https://directory.test', client_id: 'directory-app', client_secret: '', interval_seconds: 600, enabled: false,
  }));
  expect(mocks.get.mock.calls.every(([url]) => url === '/admin/org-sync/config')).toBe(true);
  expect(w.text()).toContain('无需重启');
});
it('tests without saving or importing and clears the preview when settings change', async () => {
  mocks.post.mockResolvedValue({ data: { users: 12, groups: 3 } });
  const w = render(); await flushPromises();
  await w.findAll('button').find(b => b.text() === '测试连接')!.trigger('click'); await flushPromises();
  expect(mocks.post).toHaveBeenCalledWith('/admin/org-sync/test', expect.anything(), { timeout: 130000 });
  expect(w.text()).toContain('12 位用户、3 个组');
  expect(mocks.put).not.toHaveBeenCalled();
  await w.find('input[type=number]').setValue('600');
  expect(w.text()).not.toContain('12 位用户、3 个组');
});
it('shows safe permission errors and disables file-managed configuration', async () => {
  mocks.get.mockResolvedValue({ data: { ...base, read_only: true, source_locked: true } });
  const w = render(); await flushPromises();
  expect(w.find('fieldset').attributes('disabled')).toBeDefined();
  expect(w.find('input').attributes('readonly')).toBeDefined();
  expect(w.text()).not.toContain('保存配置');
  mocks.get.mockRejectedValue({ response: { status: 403 } });
  const denied = render(); await flushPromises();
  expect(denied.text()).toContain('只有平台管理员');
  expect(denied.find('form').exists()).toBe(false);
});
it('does not show a false success for an invalid source', async () => {
  mocks.post.mockRejectedValue({ response: { data: { error: 'invalid_snapshot' } } });
  const w = render(); await flushPromises();
  await w.findAll('button').find(b => b.text() === '测试连接')!.trigger('click'); await flushPromises();
  expect(w.find('[role=alert]').text()).toContain('本次未导入');
  expect(w.find('[role=status]').exists()).toBe(false);
});
