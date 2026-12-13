import { defineAsyncComponent, ref } from 'vue';

export const FilePreview = defineAsyncComponent(() => import('@/views/Editor.vue'));

/** Resolve an app's openPath request when its host preview closes. */
export function useAppFilePreview() {
  const previewPath = ref('');
  let previewDone: (() => void) | undefined;
  function closePreview() {
    previewPath.value = '';
    previewDone?.();
    previewDone = undefined;
  }
  function openFile(path: string): Promise<void> {
    if (previewPath.value) return Promise.resolve();
    previewPath.value = path;
    return new Promise(resolve => { previewDone = resolve; });
  }
  return { previewPath, closePreview, openFile };
}
