import { describe, expect, it, vi } from 'vitest';
import { defineComponent } from 'vue';
import { mount } from '@vue/test-utils';
import { useFolderUpload } from '@brftech/filex-core/src/composables/useFolderUpload';
import FolderUploadModal from '@brftech/filex-core/src/modals/FolderUploadModal.vue';

describe('live folder batch view', () => {
  it('updates the mounted summary and retry state as the actual batch settles', async () => {
    let refuse = true;
    const api = { index: async () => ({ files: [], perm: 'editor' }), newFolder: async () => {},
      upload: vi.fn(async () => { if (refuse) throw new Error('temporary'); }) };
    let transfer!: ReturnType<typeof useFolderUpload>;
    const Host = defineComponent({
      components: { FolderUploadModal },
      setup() { transfer = useFolderUpload(api, async () => {}); return { transfer, errorText: () => 'Temporary failure' }; },
      template: `<FolderUploadModal :open="transfer.open.value" locale="en" :batch="transfer.batch.value"
        :scanning="transfer.scanning.value" :conflict="transfer.conflict.value" :error-text="errorText" @retry="transfer.run" />`,
    });
    const wrapper = mount(Host, { global: { stubs: { Modal: { template: '<div><slot/><slot name="actions"/></div>' } } } });
    await transfer.start(async () => [{ path: 'folder/x', kind: 'file', file: new File(['x'], 'x') }], 'main://');
    await vi.waitFor(() => expect(wrapper.get('[data-testid=fe-folder-upload-summary]').text()).toBe('1 completed, 0 skipped, 1 failed / 2 items.'));
    refuse = false;
    await wrapper.findAll('button').find(b => b.text() === 'Retry failed / remaining items')!.trigger('click');
    await vi.waitFor(() => expect(wrapper.get('[data-testid=fe-folder-upload-summary]').text()).toBe('2 completed, 0 skipped, 0 failed / 2 items.'));
    expect(api.upload).toHaveBeenCalledTimes(2);
    wrapper.unmount();
  });
});
