import { describe, it, expect, vi } from 'vitest';
import { mount, flushPromises } from '@vue/test-utils';
import BulkGrantPicker from '@brftech/filex-core/src/modals/BulkGrantPicker.vue';
import type { FileApi } from '@brftech/filex-core/src/composables/useFileApi';

function setup(directAdd = false) {
  const grants: any[] = [];
  const api = {
    listPermissions: vi.fn(async () => ({ direct: grants, inherited: [], storage_rbac: true })),
    searchGroups: vi.fn(async () => ({ groups: [{ id: 4, name: 'Finance' }, { id: 5, name: 'Support' }] })),
    searchUsers: vi.fn(async () => ({ users: [{ id: 4, display_name: 'Ada', email: 'ada@test', role: 'viewer' }] })),
    addPermission: vi.fn(async (g: any) => { grants.push({ ...g, id: grants.length + 1, kind: g.group_id ? 'group' : 'user' }); }),
  };
  const w = mount(BulkGrantPicker, { attachTo: document.body, props: { api: api as unknown as FileApi, path: 'files://deep/design', locale: 'en', disabled: false, directAdd } });
  const search = async () => { await new Promise(r => setTimeout(r, 210)); await flushPromises(); };
  return { w, api, grants, search };
}
describe('batch grants in the original share dialog', () => {
  it('shows the tree immediately, stays open across focus changes and keeps parent selection independent', async () => {
    const { w, api, search } = setup(true);
    api.searchGroups.mockResolvedValue({ groups: [{ id: 4, name: 'Finance' }, { id: 5, name: 'Support', parent_id: 4 }] } as any);
    await search();
    expect(w.find('[data-testid="bulk-picker-toggle"]').exists()).toBe(false);
    expect(w.get('[data-testid="bulk-picker"]').isVisible()).toBe(true);
    expect(w.get('[data-testid="bulk-add"]').attributes('disabled')).toBeDefined();
    expect(w.find('[data-testid="bulk-target-group:5"]').exists()).toBe(false);
    await w.get('.fe-share__bulk-arrow').trigger('click');
    await w.get('[data-testid="bulk-target-group:5"]').setValue(true);
    expect((w.get('[data-testid="bulk-target-group:4"]').element as HTMLInputElement).checked).toBe(false);
    // Safari can focus the explorer outside the picker before a label click.
    await w.get('[data-testid="bulk-search"]').trigger('focusout', { relatedTarget: document.body });
    document.body.dispatchEvent(new Event('pointerdown', { bubbles: true }));
    window.dispatchEvent(new Event('blur'));
    await flushPromises();
    expect(w.get('[data-testid="bulk-picker"]').isVisible()).toBe(true);
    expect(w.get('[data-testid="bulk-selected-count"]').text()).toContain('1');
    expect(w.find('[data-testid="bulk-preview"]').exists()).toBe(false);
    await w.get('[data-testid="bulk-add"]').trigger('click'); await flushPromises();
    expect(api.addPermission).toHaveBeenCalledTimes(1);
    expect(api.addPermission).toHaveBeenCalledWith({path:'files://deep/design',group_id:5,level:'viewer'});
    expect(w.get('[data-testid="bulk-picker"]').isVisible()).toBe(true);
    expect(w.get('[data-testid="bulk-selected-count"]').text()).toContain('0');
    w.unmount();
  });
  it('keeps mixed selections across tabs, clears the previous query and explains an empty tree search', async () => {
    const { w, api, search } = setup(true); await search();
    await w.get('[data-testid="bulk-search"]').setValue('no matching group'); await search();
    expect(w.get('[data-testid="bulk-picker"]').text()).toContain('No matching recipients');
    await w.get('[data-testid="bulk-search"]').setValue('Finance'); await search();
    await w.get('[data-testid="bulk-target-group:4"]').setValue(true);
    await w.get('[data-testid="bulk-users"]').trigger('click'); await search();
    expect((w.get('[data-testid="bulk-search"]').element as HTMLInputElement).value).toBe('');
    await w.get('[data-testid="bulk-target-user:4"]').setValue(true);
    expect(w.findAll('.fe-share__bulk-chip')).toHaveLength(2);
    await w.get('[data-testid="bulk-level-editor"]').trigger('click');
    await w.get('[data-testid="bulk-add"]').trigger('click'); await flushPromises();
    expect(api.addPermission.mock.calls.map(c => c[0])).toEqual([
      { path: 'files://deep/design', group_id: 4, level: 'editor' },
      { path: 'files://deep/design', user_id: 4, level: 'viewer' },
    ]);
    expect(w.get('[data-testid="bulk-picker"]').isVisible()).toBe(true);
    w.unmount();
  });
  it('retains group owner confirmation in direct mode', async () => {
    const { w, api, search } = setup(true); await search();
    await w.get('[data-testid="bulk-target-group:4"]').setValue(true);
    await w.get('[data-testid="bulk-level-owner"]').trigger('click');
    await w.get('[data-testid="bulk-add"]').trigger('click'); await flushPromises();
    expect(api.addPermission).not.toHaveBeenCalled();
    expect(w.get('[data-testid="bulk-submit"]').attributes('disabled')).toBeDefined();
    await w.get('[data-testid="bulk-owner-confirm"]').setValue(true);
    await w.get('[data-testid="bulk-submit"]').trigger('click'); await flushPromises();
    expect(api.addPermission).toHaveBeenCalledWith({path:'files://deep/design',group_id:4,level:'owner'}); w.unmount();
  });
  it('opens a bounded picker, keeps selections when done and collapses it for preview', async () => {
    const { w, api, search } = setup(); await search();
    expect(w.get('[data-testid="bulk-picker"]').isVisible()).toBe(false);
    await w.get('[data-testid="bulk-picker-toggle"]').trigger('click');
    expect(w.get('[data-testid="bulk-picker"]').isVisible()).toBe(true);
    await w.get('[data-testid="bulk-target-group:4"]').setValue(true);
    await w.get('[data-testid="bulk-picker-done"]').trigger('click');
    expect(w.get('[data-testid="bulk-picker"]').isVisible()).toBe(false);
    expect(w.findAll('.fe-share__bulk-chip')).toHaveLength(1);
    await w.get('[data-testid="bulk-preview"]').trigger('click'); await flushPromises();
    expect(w.get('[data-testid="bulk-plan"]').text()).toContain('Finance');
    expect(api.addPermission).not.toHaveBeenCalled(); w.unmount();
  });
  it('keeps multiple groups and users across searches, previews before writing and caps viewer users', async () => {
    const { w, api, search } = setup(); await search();
    await w.get('[data-testid="bulk-target-group:4"]').setValue(true);
    await w.get('[data-testid="bulk-target-group:5"]').setValue(true);
    await w.get('[data-testid="bulk-users"]').trigger('click'); await search();
    await w.get('[data-testid="bulk-target-user:4"]').setValue(true);
    await w.get('[data-testid="bulk-level-editor"]').trigger('click');
    await w.get('[data-testid="bulk-preview"]').trigger('click'); await flushPromises();
    expect(api.addPermission).not.toHaveBeenCalled();
    expect(w.get('[data-testid="bulk-plan"]').text()).toContain('files://deep/design');
    await w.get('[data-testid="bulk-submit"]').trigger('click'); await flushPromises();
    expect(api.addPermission).toHaveBeenCalledTimes(3);
    expect(api.addPermission).toHaveBeenCalledWith({ path: 'files://deep/design', user_id: 4, level: 'viewer' });
    expect(api.addPermission).toHaveBeenCalledWith({ path: 'files://deep/design', group_id: 4, level: 'editor' });
    w.unmount();
  });
  it('requires explicit group owner confirmation and preserves direct grants', async () => {
    const { w, api, grants, search } = setup(); grants.push({ kind: 'group', group_id: 4, level: 'viewer' }); await search();
    await w.get('[data-testid="bulk-target-group:4"]').setValue(true); await w.get('[data-testid="bulk-target-group:5"]').setValue(true);
    await w.get('[data-testid="bulk-level-owner"]').trigger('click'); await w.get('[data-testid="bulk-preview"]').trigger('click'); await flushPromises();
    expect(w.get('[data-testid="bulk-submit"]').attributes('disabled')).toBeDefined();
    await w.get('[data-testid="bulk-owner-confirm"]').setValue(true); await w.get('[data-testid="bulk-submit"]').trigger('click'); await flushPromises();
    expect(api.addPermission).toHaveBeenCalledTimes(1); expect(api.addPermission).toHaveBeenCalledWith(expect.objectContaining({ group_id: 5, level: 'owner' }));
    expect(grants[0].level).toBe('viewer'); w.unmount();
  });
  it('invalidates confirmation if permissions changed after preview', async () => {
    const { w, api, grants, search } = setup(); await search(); await w.get('[data-testid="bulk-target-group:4"]').setValue(true);
    await w.get('[data-testid="bulk-preview"]').trigger('click'); await flushPromises(); grants.push({ kind: 'group', group_id: 4, level: 'owner' });
    await w.get('[data-testid="bulk-submit"]').trigger('click'); await flushPromises();
    expect(api.addPermission).not.toHaveBeenCalled(); expect(w.text()).toContain('Permissions changed'); w.unmount();
  });
  it('reports partial success and retries only remaining targets', async () => {
    const { w, api, search } = setup(); await search();
    await w.get('[data-testid="bulk-target-group:4"]').setValue(true); await w.get('[data-testid="bulk-target-group:5"]').setValue(true);
    const original = api.addPermission.getMockImplementation()!;
    api.addPermission.mockImplementationOnce(original).mockRejectedValueOnce(new Error('denied'));
    await w.get('[data-testid="bulk-preview"]').trigger('click'); await flushPromises(); await w.get('[data-testid="bulk-submit"]').trigger('click'); await flushPromises();
    expect(w.get('[data-testid="bulk-outcome"]').text()).toContain('denied');
    expect((w.get('[data-testid="bulk-target-group:4"]').element as HTMLInputElement).checked).toBe(false);
    expect((w.get('[data-testid="bulk-target-group:5"]').element as HTMLInputElement).checked).toBe(true);
    await w.get('[data-testid="bulk-preview"]').trigger('click'); await flushPromises(); await w.get('[data-testid="bulk-submit"]').trigger('click'); await flushPromises();
    expect(api.addPermission.mock.calls.map(c => c[0].group_id)).toEqual([4,5,5]); w.unmount();
  });
  it('does not submit when permission refresh fails or RBAC is off', async () => {
    const { w, api, search } = setup(); await search(); await w.get('[data-testid="bulk-target-group:4"]').setValue(true);
    api.listPermissions.mockRejectedValueOnce(new Error('offline')); await w.get('[data-testid="bulk-preview"]').trigger('click'); await flushPromises();
    expect(w.find('[data-testid="bulk-submit"]').exists()).toBe(false);
    api.listPermissions.mockResolvedValueOnce({ direct: [], inherited: [], storage_rbac: false }); await w.get('[data-testid="bulk-preview"]').trigger('click'); await flushPromises();
    expect(api.addPermission).not.toHaveBeenCalled(); expect(w.find('[data-testid="bulk-submit"]').exists()).toBe(false); w.unmount();
  });
  it('skips inherited higher access and blocks writes while disabled', async () => {
    const { w, api, search } = setup(); await search();
    await w.get('[data-testid="bulk-target-group:4"]').setValue(true);
    api.listPermissions.mockResolvedValue({ direct: [], inherited: [{ kind: 'group', group_id: 4, level: 'owner' }] as any, storage_rbac: true });
    await w.get('[data-testid="bulk-preview"]').trigger('click'); await flushPromises();
    expect(w.get('[data-testid="bulk-plan"]').text()).toContain('Keep existing access');
    await w.setProps({ disabled: true }); await w.get('[data-testid="bulk-submit"]').trigger('click'); await flushPromises();
    expect(api.addPermission).not.toHaveBeenCalled();
    await w.setProps({ disabled: false }); await w.get('[data-testid="bulk-submit"]').trigger('click'); await flushPromises();
    expect(api.addPermission).not.toHaveBeenCalled(); w.unmount();
  });
  it('ignores a stale search response and keeps prior selections across a search failure', async () => {
    const { w, api, search } = setup(); await search();
    await w.get('[data-testid="bulk-target-group:4"]').setValue(true);
    let resolve!: (v: { groups: { id: number; name: string }[] }) => void;
    api.searchGroups.mockImplementationOnce(() => new Promise(r => { resolve = r; }));
    await w.get('[data-testid="bulk-search"]').setValue('old'); await search();
    await w.get('[data-testid="bulk-search"]').setValue('new'); await search();
    resolve({ groups: [{ id: 99, name: 'Stale' }] }); await flushPromises();
    expect(w.find('[data-testid="bulk-target-group:99"]').exists()).toBe(false);
    api.searchGroups.mockRejectedValueOnce(new Error('search unavailable'));
    await w.get('[data-testid="bulk-search"]').setValue('error'); await search();
    expect(w.text()).toContain('search unavailable');
    expect(w.get('[data-testid="bulk-preview"]').attributes('disabled')).toBeUndefined();
    w.unmount();
  });

});
