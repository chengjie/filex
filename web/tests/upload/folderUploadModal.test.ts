import { describe, expect, it } from 'vitest';
import { mount } from '@vue/test-utils';
import FolderUploadModal from '@brftech/filex-core/src/modals/FolderUploadModal.vue';
import { createFolderUpload } from '@brftech/filex-core/src/lib/folderUpload';
const base = { open: true, locale: 'en', scanning: false, batch: createFolderUpload([{ path: 'empty', kind: 'dir' }], 'main://'), errorText: () => 'Denied' };
const global = { stubs: { Modal: { template: '<div><slot/><slot name="actions"/></div>' } } };
describe('folder upload choices', () => {
  it('offers merge for directories and emits apply-all with the choice', async () => {
    const wrapper = mount(FolderUploadModal, { global, props: { ...base, conflict: { path: 'main://empty', incoming: 'dir', existing: 'dir' } } });
    await wrapper.get('input[type=checkbox]').setValue(true);
    const merge = wrapper.findAll('button').find(b => b.text() === 'Merge folders')!;
    await merge.trigger('click');
    expect(wrapper.emitted('decide')).toEqual([['replace', true]]);
    wrapper.unmount();
  });
  it('does not offer replacement across file/directory kinds', () => {
    const wrapper = mount(FolderUploadModal, { global, props: { ...base, conflict: { path: 'main://empty', incoming: 'dir', existing: 'file' } } });
    expect(wrapper.text()).not.toContain('Replace file'); expect(wrapper.text()).not.toContain('Merge folders');
    expect(wrapper.text()).toContain('Keep both'); expect(wrapper.text()).toContain('Skip');
    wrapper.unmount();
  });
  it('shows failed rows and a retry button after a partial failure', () => {
    const batch = createFolderUpload([{ path: 'empty', kind: 'dir' }], 'main://');
    batch.entries[0].status = 'error'; batch.entries[0].error = new Error('403');
    const wrapper = mount(FolderUploadModal, { global, props: { ...base, batch, conflict: null } });
    expect(wrapper.text()).toContain('Denied'); expect(wrapper.text()).toContain('Retry failed / remaining items');
    expect(wrapper.get('[data-testid=fe-folder-upload-summary]').text()).toContain('1 failed');
    wrapper.unmount();
  });
});
